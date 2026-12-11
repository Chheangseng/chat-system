package invite

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/realtime"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	DefaultPageLimit = 25
	MaxPageLimit     = 100
)

func ClampLimit(limit int) int {
	if limit <= 0 {
		return DefaultPageLimit
	}
	if limit > MaxPageLimit {
		return MaxPageLimit
	}
	return limit
}

type UserChecker interface {
	Exists(ctx context.Context, id uuid.UUID) (bool, error)
}

type Service struct {
	repo        Repository
	roomRepo    room.Repository
	userChecker UserChecker
	notifier    realtime.Notifier
}

func NewService(repo Repository, roomRepo room.Repository, userChecker UserChecker, notifier realtime.Notifier) *Service {
	return &Service{
		repo:        repo,
		roomRepo:    roomRepo,
		userChecker: userChecker,
		notifier:    notifier,
	}
}

func (s *Service) SendInvite(ctx context.Context, roomID, inviterID, inviteeID uuid.UUID) (*InviteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if inviterID == inviteeID {
		return nil, CannotInviteSelf()
	}

	rm, err := s.roomRepo.FindByID(ctx, roomID)
	if err != nil {
		if errors.Is(err, room.ErrRoomNotFound) {
			return nil, room.RoomNotFound(fmt.Errorf("room %s: %w", roomID, err))
		}
		return nil, apperr.Internal("failed to load room", fmt.Errorf("find room %s: %w", roomID, err))
	}

	inviter, err := s.roomRepo.FindMember(ctx, roomID, inviterID)
	if err != nil {
		if errors.Is(err, room.ErrNotRoomMember) {
			return nil, room.NotRoomMember(fmt.Errorf("room %s inviter %s: %w", roomID, inviterID, err))
		}
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("find member room %s user %s: %w", roomID, inviterID, err))
	}
	if inviter.Role != room.RoleOwner {
		return nil, room.NotRoomOwner(nil)
	}

	// For 1-on-1 rooms, only the original pair defined by DirectKey is allowed.
	if rm.Type == room.RoomTypeDirect {
		if rm.DirectKey == nil || *rm.DirectKey != room.BuildDirectKey(inviterID, inviteeID) {
			return nil, DirectRoomInviteDenied()
		}
	}

	exists, err := s.userChecker.Exists(ctx, inviteeID)
	if err != nil {
		return nil, apperr.Internal("failed to verify invitee", fmt.Errorf("check user %s: %w", inviteeID, err))
	}
	if !exists {
		return nil, InviteeNotFound(fmt.Errorf("user %s: %w", inviteeID, ErrInviteeNotFound))
	}

	isMember, err := s.roomRepo.IsMember(ctx, roomID, inviteeID)
	if err != nil {
		return nil, apperr.Internal("failed to check invitee membership", fmt.Errorf("check membership room %s user %s: %w", roomID, inviteeID, err))
	}
	if isMember {
		return nil, AlreadyRoomMember(nil)
	}

	hasPending, err := s.repo.HasPendingInvite(ctx, roomID, inviteeID)
	if err != nil {
		return nil, apperr.Internal("failed to check pending invites", fmt.Errorf("check pending invite room %s user %s: %w", roomID, inviteeID, err))
	}
	if hasPending {
		return nil, InviteAlreadyPending(nil)
	}

	inv := &RoomInvite{
		RoomID:    roomID,
		InviterID: inviterID,
		InviteeID: inviteeID,
		Status:    StatusPending,
	}
	if err := s.repo.Create(ctx, inv); err != nil {
		if apperr.IsUniqueViolation(err) {
			return nil, InviteAlreadyPending(fmt.Errorf("%w: %w", ErrInviteAlreadyPending, err))
		}
		return nil, apperr.Internal("failed to create invite", fmt.Errorf("create invite room %s invitee %s: %w", roomID, inviteeID, err))
	}

	resp := toInviteResponse(inv)
	if s.notifier != nil {
		s.notifier.SendToUser(inviteeID, realtime.NewEvent(realtime.EventInviteReceived, resp))
	}
	return &resp, nil
}

func (s *Service) ListMyPendingInvites(ctx context.Context, userID uuid.UUID, beforeID *uuid.UUID, limit int) (*ListInvitesResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	clamped := ClampLimit(limit)
	invites, err := s.repo.ListPendingByInvitee(ctx, userID, beforeID, clamped+1)
	if err != nil {
		return nil, apperr.Internal("failed to list invites", fmt.Errorf("list pending invites for user %s: %w", userID, err))
	}
	return paginateInvites(invites, clamped), nil
}

func (s *Service) ListRoomInvites(ctx context.Context, roomID, actorID uuid.UUID, beforeID *uuid.UUID, limit int) (*ListInvitesResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	member, err := s.roomRepo.FindMember(ctx, roomID, actorID)
	if err != nil {
		if errors.Is(err, room.ErrNotRoomMember) {
			return nil, room.NotRoomMember(fmt.Errorf("room %s user %s: %w", roomID, actorID, err))
		}
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("find member room %s user %s: %w", roomID, actorID, err))
	}
	if member.Role != room.RoleOwner {
		return nil, room.NotRoomOwner(nil)
	}

	clamped := ClampLimit(limit)
	invites, err := s.repo.ListByRoom(ctx, roomID, beforeID, clamped+1)
	if err != nil {
		return nil, apperr.Internal("failed to list room invites", fmt.Errorf("list invites for room %s: %w", roomID, err))
	}
	return paginateInvites(invites, clamped), nil
}

func paginateInvites(invites []RoomInvite, limit int) *ListInvitesResponse {
	hasMore := len(invites) > limit
	if hasMore {
		invites = invites[:limit]
	}

	out := make([]InviteResponse, 0, len(invites))
	for i := range invites {
		out = append(out, toInviteResponse(&invites[i]))
	}

	var nextCursor *uuid.UUID
	if hasMore && len(out) > 0 {
		lastID := out[len(out)-1].ID
		nextCursor = &lastID
	}

	return &ListInvitesResponse{
		Invites:    out,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}
}

func (s *Service) AcceptInvite(ctx context.Context, inviteID, userID uuid.UUID) (*InviteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	inv, err := s.repo.FindByID(ctx, inviteID)
	if err != nil {
		if errors.Is(err, ErrInviteNotFound) {
			return nil, InviteNotFound(fmt.Errorf("invite %s: %w", inviteID, err))
		}
		return nil, apperr.Internal("failed to load invite", fmt.Errorf("find invite %s: %w", inviteID, err))
	}
	if inv.InviteeID != userID {
		return nil, NotInviteRecipient()
	}
	if inv.Status != StatusPending {
		return nil, InviteNotPending()
	}

	now := time.Now().UTC()
	inv.Status = StatusAccepted
	inv.RespondedAt = &now

	member := &room.RoomMember{
		RoomID:   inv.RoomID,
		UserID:   userID,
		Role:     room.RoleMember,
		JoinedAt: now,
	}

	err = s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.repo.UpdateTx(ctx, tx, inv); err != nil {
			return err
		}
		return s.roomRepo.AddMemberTx(ctx, tx, member)
	})
	if err != nil {
		if apperr.IsUniqueViolation(err) {
			return nil, AlreadyRoomMember(fmt.Errorf("%w: %w", ErrAlreadyRoomMember, err))
		}
		return nil, apperr.Internal("failed to accept invite", fmt.Errorf("accept invite %s user %s: %w", inviteID, userID, err))
	}

	resp := toInviteResponse(inv)
	if s.notifier != nil {
		if memberIDs, err := s.roomRepo.ListMemberIDs(ctx, inv.RoomID); err == nil {
			s.notifier.SendToUsers(memberIDs, realtime.NewEvent(realtime.EventInviteAccepted, resp))
		}
	}
	return &resp, nil
}

func (s *Service) DeclineInvite(ctx context.Context, inviteID, userID uuid.UUID) (*InviteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	inv, err := s.repo.FindByID(ctx, inviteID)
	if err != nil {
		if errors.Is(err, ErrInviteNotFound) {
			return nil, InviteNotFound(fmt.Errorf("invite %s: %w", inviteID, err))
		}
		return nil, apperr.Internal("failed to load invite", fmt.Errorf("find invite %s: %w", inviteID, err))
	}
	if inv.InviteeID != userID {
		return nil, NotInviteRecipient()
	}
	if inv.Status != StatusPending {
		return nil, InviteNotPending()
	}

	now := time.Now().UTC()
	inv.Status = StatusDeclined
	inv.RespondedAt = &now

	if err := s.repo.Update(ctx, inv); err != nil {
		return nil, apperr.Internal("failed to decline invite", fmt.Errorf("decline invite %s: %w", inviteID, err))
	}

	resp := toInviteResponse(inv)
	return &resp, nil
}

func (s *Service) RevokeInvite(ctx context.Context, inviteID, actorID uuid.UUID) (*InviteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	inv, err := s.repo.FindByID(ctx, inviteID)
	if err != nil {
		if errors.Is(err, ErrInviteNotFound) {
			return nil, InviteNotFound(fmt.Errorf("invite %s: %w", inviteID, err))
		}
		return nil, apperr.Internal("failed to load invite", fmt.Errorf("find invite %s: %w", inviteID, err))
	}

	member, err := s.roomRepo.FindMember(ctx, inv.RoomID, actorID)
	if err != nil {
		if errors.Is(err, room.ErrNotRoomMember) {
			return nil, room.NotRoomMember(fmt.Errorf("room %s actor %s: %w", inv.RoomID, actorID, err))
		}
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("find member room %s user %s: %w", inv.RoomID, actorID, err))
	}
	if member.Role != room.RoleOwner {
		return nil, room.NotRoomOwner(nil)
	}
	if inv.Status != StatusPending {
		return nil, InviteNotPending()
	}

	now := time.Now().UTC()
	inv.Status = StatusRevoked
	inv.RespondedAt = &now

	if err := s.repo.Update(ctx, inv); err != nil {
		return nil, apperr.Internal("failed to revoke invite", fmt.Errorf("revoke invite %s: %w", inviteID, err))
	}

	resp := toInviteResponse(inv)
	return &resp, nil
}
