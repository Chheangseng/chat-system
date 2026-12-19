package invite

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/outbox"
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

type MemberCacheInvalidator interface {
	InvalidateMemberCache(ctx context.Context, roomID, userID uuid.UUID)
}

type Service struct {
	repo        Repository
	roomRepo    room.Repository
	userChecker UserChecker
	notifier    realtime.Notifier
	invalidator MemberCacheInvalidator
}

func NewService(repo Repository, roomRepo room.Repository, userChecker UserChecker, notifier realtime.Notifier) *Service {
	return &Service{
		repo:        repo,
		roomRepo:    roomRepo,
		userChecker: userChecker,
		notifier:    notifier,
	}
}

func (s *Service) WithCacheInvalidator(inv MemberCacheInvalidator) *Service {
	s.invalidator = inv
	return s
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
	if rm.Status == room.StatusArchived {
		return nil, room.RoomArchived()
	}
	if rm.Status == room.StatusFrozen {
		return nil, room.RoomFrozen()
	}

	inviter, err := s.roomRepo.FindMember(ctx, roomID, inviterID)
	if err != nil {
		if errors.Is(err, room.ErrNotRoomMember) {
			return nil, room.NotRoomMember(fmt.Errorf("room %s inviter %s: %w", roomID, inviterID, err))
		}
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("find member room %s user %s: %w", roomID, inviterID, err))
	}
	if inviter.Role.Power() < room.RoleAdmin.Power() {
		return nil, room.InsufficientRole("only room owners and admins can send invites")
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

	if existing, err := s.roomRepo.FindMemberAny(ctx, roomID, inviteeID); err == nil {
		if existing.BannedAt != nil {
			return nil, room.MemberBanned()
		}
		if existing.LeftAt == nil {
			return nil, AlreadyRoomMember(nil)
		}
	} else if !errors.Is(err, room.ErrNotRoomMember) {
		return nil, apperr.Internal("failed to check invitee membership", fmt.Errorf("check membership room %s user %s: %w", roomID, inviteeID, err))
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
	err = s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Create(inv).Error; err != nil {
			return err
		}
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "invite.received",
			AggregateType: "invite",
			AggregateID:   inv.ID,
			RoomID:        &roomID,
			ActorID:       &inviterID,
			Payload:       map[string]any{"invite_id": inv.ID, "room_id": roomID, "invitee_id": inviteeID},
		})
	})
	if err != nil {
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
	if member.Role.Power() < room.RoleAdmin.Power() {
		return nil, room.InsufficientRole("only room owners and admins can list room invites")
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

	now := time.Now().UTC()
	var updated *RoomInvite
	err = s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		u, err := s.repo.TransitionPendingTx(ctx, tx, inviteID, StatusAccepted, now)
		if err != nil {
			return err
		}
		if _, _, err := s.roomRepo.UpsertRejoinMemberTx(ctx, tx, u.RoomID, userID, room.RoleMember, now); err != nil {
			return err
		}
		updated = u
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "invite.accepted",
			AggregateType: "invite",
			AggregateID:   u.ID,
			RoomID:        &u.RoomID,
			ActorID:       &userID,
			Payload:       map[string]any{"invite_id": u.ID, "room_id": u.RoomID, "user_id": userID},
		})
	})
	if err != nil {
		if errors.Is(err, ErrInviteNotPending) {
			return nil, InviteNotPending()
		}
		if errors.Is(err, room.ErrMemberBanned) {
			return nil, room.MemberBanned()
		}
		if apperr.IsUniqueViolation(err) {
			return nil, AlreadyRoomMember(fmt.Errorf("%w: %w", ErrAlreadyRoomMember, err))
		}
		return nil, apperr.Internal("failed to accept invite", fmt.Errorf("accept invite %s user %s: %w", inviteID, userID, err))
	}

	if s.invalidator != nil {
		s.invalidator.InvalidateMemberCache(ctx, updated.RoomID, userID)
	}
	resp := toInviteResponse(updated)
	if s.notifier != nil {
		s.notifier.SubscribeUserToRoom(userID, updated.RoomID)
		s.notifier.SendToRoom(updated.RoomID, realtime.NewEvent(realtime.EventInviteAccepted, resp))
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
	var updated *RoomInvite
	if db := s.repo.DB(); db == nil {
		inv.Status = StatusDeclined
		inv.RespondedAt = &now
		if err := s.repo.Update(ctx, inv); err != nil {
			return nil, apperr.Internal("failed to decline invite", fmt.Errorf("decline invite %s: %w", inviteID, err))
		}
		updated = inv
	} else {
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			u, err := s.repo.TransitionPendingTx(ctx, tx, inviteID, StatusDeclined, now)
			if err != nil {
				return err
			}
			updated = u
			return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
				EventType:     "invite.declined",
				AggregateType: "invite",
				AggregateID:   u.ID,
				RoomID:        &u.RoomID,
				ActorID:       &userID,
				Payload:       map[string]any{"invite_id": u.ID, "room_id": u.RoomID, "user_id": userID},
			})
		})
	}
	if err != nil {
		if errors.Is(err, ErrInviteNotPending) {
			return nil, InviteNotPending()
		}
		return nil, apperr.Internal("failed to decline invite", fmt.Errorf("decline invite %s: %w", inviteID, err))
	}

	resp := toInviteResponse(updated)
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
	if member.Role.Power() < room.RoleAdmin.Power() {
		return nil, room.InsufficientRole("only room owners and admins can revoke invites")
	}

	now := time.Now().UTC()
	var updated *RoomInvite
	err = s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		u, err := s.repo.TransitionPendingTx(ctx, tx, inviteID, StatusRevoked, now)
		if err != nil {
			return err
		}
		updated = u
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "invite.revoked",
			AggregateType: "invite",
			AggregateID:   u.ID,
			RoomID:        &u.RoomID,
			ActorID:       &actorID,
			Payload:       map[string]any{"invite_id": u.ID, "room_id": u.RoomID, "actor_id": actorID},
		})
	})
	if err != nil {
		if errors.Is(err, ErrInviteNotPending) {
			return nil, InviteNotPending()
		}
		return nil, apperr.Internal("failed to revoke invite", fmt.Errorf("revoke invite %s: %w", inviteID, err))
	}

	resp := toInviteResponse(updated)
	return &resp, nil
}
