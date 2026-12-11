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
		return nil, apperr.BadRequest("CANNOT_INVITE_SELF", "cannot invite yourself", ErrCannotInviteSelf)
	}

	rm, err := s.roomRepo.FindByID(ctx, roomID)
	if err != nil {
		if errors.Is(err, room.ErrRoomNotFound) {
			return nil, apperr.NotFound("ROOM_NOT_FOUND", "room not found", fmt.Errorf("room %s: %w", roomID, err))
		}
		return nil, apperr.Internal("failed to load room", fmt.Errorf("find room %s: %w", roomID, err))
	}

	inviter, err := s.roomRepo.FindMember(ctx, roomID, inviterID)
	if err != nil {
		if errors.Is(err, room.ErrNotRoomMember) {
			return nil, apperr.Forbidden("NOT_ROOM_MEMBER", "user is not a member of this room", fmt.Errorf("room %s inviter %s: %w", roomID, inviterID, err))
		}
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("find member room %s user %s: %w", roomID, inviterID, err))
	}
	if inviter.Role != room.RoleOwner {
		return nil, apperr.Forbidden("NOT_ROOM_OWNER", "only the room owner can perform this action", room.ErrNotRoomOwner)
	}

	// For 1-on-1 rooms, only the original pair defined by DirectKey is allowed.
	if rm.Type == room.RoomTypeDirect {
		if rm.DirectKey == nil || *rm.DirectKey != room.BuildDirectKey(inviterID, inviteeID) {
			return nil, apperr.BadRequest("DIRECT_ROOM_INVITE_DENIED", "cannot invite a third user to a direct room", ErrDirectRoomInviteDenied)
		}
	}

	exists, err := s.userChecker.Exists(ctx, inviteeID)
	if err != nil {
		return nil, apperr.Internal("failed to verify invitee", fmt.Errorf("check user %s: %w", inviteeID, err))
	}
	if !exists {
		return nil, apperr.NotFound("INVITEE_NOT_FOUND", "invitee user not found", fmt.Errorf("user %s: %w", inviteeID, ErrInviteeNotFound))
	}

	isMember, err := s.roomRepo.IsMember(ctx, roomID, inviteeID)
	if err != nil {
		return nil, apperr.Internal("failed to check invitee membership", fmt.Errorf("check membership room %s user %s: %w", roomID, inviteeID, err))
	}
	if isMember {
		return nil, apperr.Conflict("ALREADY_ROOM_MEMBER", "user is already a member of this room", ErrAlreadyRoomMember)
	}

	hasPending, err := s.repo.HasPendingInvite(ctx, roomID, inviteeID)
	if err != nil {
		return nil, apperr.Internal("failed to check pending invites", fmt.Errorf("check pending invite room %s user %s: %w", roomID, inviteeID, err))
	}
	if hasPending {
		return nil, apperr.Conflict("INVITE_ALREADY_PENDING", "user already has a pending invite to this room", ErrInviteAlreadyPending)
	}

	inv := &RoomInvite{
		RoomID:    roomID,
		InviterID: inviterID,
		InviteeID: inviteeID,
		Status:    StatusPending,
	}
	if err := s.repo.Create(ctx, inv); err != nil {
		if apperr.IsUniqueViolation(err) {
			return nil, apperr.Conflict("INVITE_ALREADY_PENDING", "user already has a pending invite to this room", fmt.Errorf("%w: %w", ErrInviteAlreadyPending, err))
		}
		return nil, apperr.Internal("failed to create invite", fmt.Errorf("create invite room %s invitee %s: %w", roomID, inviteeID, err))
	}

	resp := toInviteResponse(inv)
	if s.notifier != nil {
		s.notifier.SendToUser(inviteeID, realtime.NewEvent(realtime.EventInviteReceived, resp))
	}
	return &resp, nil
}

func (s *Service) ListMyPendingInvites(ctx context.Context, userID uuid.UUID) ([]InviteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	invites, err := s.repo.ListPendingByInvitee(ctx, userID)
	if err != nil {
		return nil, apperr.Internal("failed to list invites", fmt.Errorf("list pending invites for user %s: %w", userID, err))
	}
	out := make([]InviteResponse, 0, len(invites))
	for i := range invites {
		out = append(out, toInviteResponse(&invites[i]))
	}
	return out, nil
}

func (s *Service) ListRoomInvites(ctx context.Context, roomID, actorID uuid.UUID) ([]InviteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	member, err := s.roomRepo.FindMember(ctx, roomID, actorID)
	if err != nil {
		if errors.Is(err, room.ErrNotRoomMember) {
			return nil, apperr.Forbidden("NOT_ROOM_MEMBER", "user is not a member of this room", fmt.Errorf("room %s user %s: %w", roomID, actorID, err))
		}
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("find member room %s user %s: %w", roomID, actorID, err))
	}
	if member.Role != room.RoleOwner {
		return nil, apperr.Forbidden("NOT_ROOM_OWNER", "only the room owner can perform this action", room.ErrNotRoomOwner)
	}

	invites, err := s.repo.ListByRoom(ctx, roomID)
	if err != nil {
		return nil, apperr.Internal("failed to list room invites", fmt.Errorf("list invites for room %s: %w", roomID, err))
	}
	out := make([]InviteResponse, 0, len(invites))
	for i := range invites {
		out = append(out, toInviteResponse(&invites[i]))
	}
	return out, nil
}

func (s *Service) AcceptInvite(ctx context.Context, inviteID, userID uuid.UUID) (*InviteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	inv, err := s.repo.FindByID(ctx, inviteID)
	if err != nil {
		if errors.Is(err, ErrInviteNotFound) {
			return nil, apperr.NotFound("INVITE_NOT_FOUND", "invite not found", fmt.Errorf("invite %s: %w", inviteID, err))
		}
		return nil, apperr.Internal("failed to load invite", fmt.Errorf("find invite %s: %w", inviteID, err))
	}
	if inv.InviteeID != userID {
		return nil, apperr.Forbidden("NOT_INVITE_RECIPIENT", "only the invitee can respond to this invite", ErrNotInviteRecipient)
	}
	if inv.Status != StatusPending {
		return nil, apperr.BadRequest("INVITE_NOT_PENDING", "invite is no longer pending", ErrInviteNotPending)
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
			return nil, apperr.Conflict("ALREADY_ROOM_MEMBER", "user is already a member of this room", fmt.Errorf("%w: %w", ErrAlreadyRoomMember, err))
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
			return nil, apperr.NotFound("INVITE_NOT_FOUND", "invite not found", fmt.Errorf("invite %s: %w", inviteID, err))
		}
		return nil, apperr.Internal("failed to load invite", fmt.Errorf("find invite %s: %w", inviteID, err))
	}
	if inv.InviteeID != userID {
		return nil, apperr.Forbidden("NOT_INVITE_RECIPIENT", "only the invitee can respond to this invite", ErrNotInviteRecipient)
	}
	if inv.Status != StatusPending {
		return nil, apperr.BadRequest("INVITE_NOT_PENDING", "invite is no longer pending", ErrInviteNotPending)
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
			return nil, apperr.NotFound("INVITE_NOT_FOUND", "invite not found", fmt.Errorf("invite %s: %w", inviteID, err))
		}
		return nil, apperr.Internal("failed to load invite", fmt.Errorf("find invite %s: %w", inviteID, err))
	}

	member, err := s.roomRepo.FindMember(ctx, inv.RoomID, actorID)
	if err != nil {
		if errors.Is(err, room.ErrNotRoomMember) {
			return nil, apperr.Forbidden("NOT_ROOM_MEMBER", "user is not a member of this room", fmt.Errorf("room %s actor %s: %w", inv.RoomID, actorID, err))
		}
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("find member room %s user %s: %w", inv.RoomID, actorID, err))
	}
	if member.Role != room.RoleOwner {
		return nil, apperr.Forbidden("NOT_ROOM_OWNER", "only the room owner can perform this action", room.ErrNotRoomOwner)
	}
	if inv.Status != StatusPending {
		return nil, apperr.BadRequest("INVITE_NOT_PENDING", "invite is no longer pending", ErrInviteNotPending)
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
