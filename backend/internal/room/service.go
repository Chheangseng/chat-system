package room

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/realtime"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type UserChecker interface {
	Exists(ctx context.Context, id uuid.UUID) (bool, error)
}

type InviteCreator interface {
	CreatePendingInTx(ctx context.Context, tx *gorm.DB, roomID, inviterID, inviteeID uuid.UUID) (any, error)
}

type Service struct {
	repo          Repository
	userChecker   UserChecker
	inviteCreator InviteCreator
	notifier      realtime.Notifier
}

func NewService(repo Repository, userChecker UserChecker, inviteCreator InviteCreator, notifier realtime.Notifier) *Service {
	return &Service{
		repo:          repo,
		userChecker:   userChecker,
		inviteCreator: inviteCreator,
		notifier:      notifier,
	}
}

func (s *Service) CreateDirectRoom(ctx context.Context, creatorID, targetUserID uuid.UUID) (*RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if creatorID == targetUserID {
		return nil, apperr.BadRequest("CANNOT_CHAT_WITH_SELF", "cannot create a direct room with yourself", ErrCannotChatWithSelf)
	}

	exists, err := s.userChecker.Exists(ctx, targetUserID)
	if err != nil {
		return nil, apperr.Internal("failed to verify target user", fmt.Errorf("check user %s: %w", targetUserID, err))
	}
	if !exists {
		return nil, apperr.NotFound("TARGET_USER_NOT_FOUND", "target user not found", fmt.Errorf("user %s: %w", targetUserID, ErrTargetUserNotFound))
	}

	directKey := BuildDirectKey(creatorID, targetUserID)
	if _, err := s.repo.FindDirectByKey(ctx, directKey); err == nil {
		return nil, apperr.Conflict("DIRECT_ROOM_EXISTS", "direct room already exists between these users", ErrDirectRoomExists)
	} else if !errors.Is(err, ErrRoomNotFound) {
		return nil, apperr.Internal("failed to check existing direct room", fmt.Errorf("find direct room %s: %w", directKey, err))
	}

	rm := &Room{
		Type:      RoomTypeDirect,
		DirectKey: &directKey,
		CreatedBy: creatorID,
	}
	owner := &RoomMember{
		UserID:   creatorID,
		Role:     RoleOwner,
		JoinedAt: time.Now().UTC(),
	}

	var createdInvite any
	err = s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.repo.CreateRoomWithOwnerTx(ctx, tx, rm, owner); err != nil {
			return err
		}
		if s.inviteCreator != nil {
			inv, err := s.inviteCreator.CreatePendingInTx(ctx, tx, rm.ID, creatorID, targetUserID)
			if err != nil {
				return err
			}
			createdInvite = inv
		}
		return nil
	})
	if err != nil {
		if apperr.IsUniqueViolation(err) {
			return nil, apperr.Conflict("DIRECT_ROOM_EXISTS", "direct room already exists between these users", fmt.Errorf("%w: %w", ErrDirectRoomExists, err))
		}
		return nil, apperr.Internal("failed to create direct room", fmt.Errorf("create direct room (%s, %s): %w", creatorID, targetUserID, err))
	}

	if s.notifier != nil && createdInvite != nil {
		s.notifier.SendToUser(targetUserID, realtime.NewEvent(realtime.EventInviteReceived, createdInvite))
	}

	resp := toRoomResponse(rm)
	return &resp, nil
}

func (s *Service) CreateGroupRoom(ctx context.Context, creatorID uuid.UUID, req CreateGroupRoomRequest) (*RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(req.Name)

	// Deduplicate initial invitees and skip self.
	seen := make(map[uuid.UUID]struct{}, len(req.InviteeIDs))
	invitees := make([]uuid.UUID, 0, len(req.InviteeIDs))
	for _, id := range req.InviteeIDs {
		if id == uuid.Nil || id == creatorID {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		exists, err := s.userChecker.Exists(ctx, id)
		if err != nil {
			return nil, apperr.Internal("failed to verify invitee", fmt.Errorf("check user %s: %w", id, err))
		}
		if !exists {
			return nil, apperr.NotFound("TARGET_USER_NOT_FOUND", "target user not found", fmt.Errorf("user %s: %w", id, ErrTargetUserNotFound))
		}
		seen[id] = struct{}{}
		invitees = append(invitees, id)
	}

	rm := &Room{
		Type:      RoomTypeGroup,
		Name:      name,
		CreatedBy: creatorID,
	}
	owner := &RoomMember{
		UserID:   creatorID,
		Role:     RoleOwner,
		JoinedAt: time.Now().UTC(),
	}

	type pendingNotification struct {
		inviteeID uuid.UUID
		payload   any
	}
	notifications := make([]pendingNotification, 0, len(invitees))

	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.repo.CreateRoomWithOwnerTx(ctx, tx, rm, owner); err != nil {
			return err
		}
		if s.inviteCreator != nil {
			for _, inviteeID := range invitees {
				inv, err := s.inviteCreator.CreatePendingInTx(ctx, tx, rm.ID, creatorID, inviteeID)
				if err != nil {
					return err
				}
				notifications = append(notifications, pendingNotification{inviteeID: inviteeID, payload: inv})
			}
		}
		return nil
	})
	if err != nil {
		return nil, apperr.Internal("failed to create group room", fmt.Errorf("create group room by %s: %w", creatorID, err))
	}

	if s.notifier != nil {
		for _, n := range notifications {
			s.notifier.SendToUser(n.inviteeID, realtime.NewEvent(realtime.EventInviteReceived, n.payload))
		}
	}

	resp := toRoomResponse(rm)
	return &resp, nil
}

func (s *Service) ListMyRooms(ctx context.Context, userID uuid.UUID) ([]RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	rooms, err := s.repo.ListByUserID(ctx, userID)
	if err != nil {
		return nil, apperr.Internal("failed to list rooms", fmt.Errorf("list rooms for user %s: %w", userID, err))
	}
	out := make([]RoomResponse, 0, len(rooms))
	for i := range rooms {
		out = append(out, toRoomResponse(&rooms[i]))
	}
	return out, nil
}

func (s *Service) GetRoom(ctx context.Context, roomID, userID uuid.UUID) (*RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	isMember, err := s.repo.IsMember(ctx, roomID, userID)
	if err != nil {
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("check membership room %s user %s: %w", roomID, userID, err))
	}
	if !isMember {
		return nil, apperr.Forbidden("NOT_ROOM_MEMBER", "user is not a member of this room", fmt.Errorf("room %s user %s: %w", roomID, userID, ErrNotRoomMember))
	}

	rm, err := s.repo.FindByIDWithMembers(ctx, roomID)
	if err != nil {
		if errors.Is(err, ErrRoomNotFound) {
			return nil, apperr.NotFound("ROOM_NOT_FOUND", "room not found", fmt.Errorf("room %s: %w", roomID, err))
		}
		return nil, apperr.Internal("failed to load room", fmt.Errorf("find room %s: %w", roomID, err))
	}
	resp := toRoomResponse(rm)
	return &resp, nil
}

func (s *Service) LeaveRoom(ctx context.Context, roomID, userID uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	member, err := s.repo.FindMember(ctx, roomID, userID)
	if err != nil {
		if errors.Is(err, ErrNotRoomMember) {
			return apperr.Forbidden("NOT_ROOM_MEMBER", "user is not a member of this room", fmt.Errorf("room %s user %s: %w", roomID, userID, err))
		}
		return apperr.Internal("failed to load membership", fmt.Errorf("find member room %s user %s: %w", roomID, userID, err))
	}
	if member.Role == RoleOwner {
		return apperr.BadRequest("OWNER_CANNOT_LEAVE", "room owner cannot leave the room", ErrOwnerCannotLeave)
	}

	if err := s.repo.RemoveMember(ctx, roomID, userID); err != nil {
		if errors.Is(err, ErrTargetNotRoomMember) {
			return apperr.NotFound("TARGET_NOT_ROOM_MEMBER", "user is not a member of this room", fmt.Errorf("room %s user %s: %w", roomID, userID, err))
		}
		return apperr.Internal("failed to leave room", fmt.Errorf("remove member room %s user %s: %w", roomID, userID, err))
	}

	if s.notifier != nil {
		if memberIDs, err := s.repo.ListMemberIDs(ctx, roomID); err == nil {
			s.notifier.SendToUsers(memberIDs, realtime.NewEvent(realtime.EventMemberLeft, map[string]any{
				"room_id": roomID,
				"user_id": userID,
			}))
		}
	}
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, roomID, actorID, targetUserID uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	rm, err := s.repo.FindByID(ctx, roomID)
	if err != nil {
		if errors.Is(err, ErrRoomNotFound) {
			return apperr.NotFound("ROOM_NOT_FOUND", "room not found", fmt.Errorf("room %s: %w", roomID, err))
		}
		return apperr.Internal("failed to load room", fmt.Errorf("find room %s: %w", roomID, err))
	}
	if rm.Type == RoomTypeDirect {
		return apperr.BadRequest("CANNOT_REMOVE_IN_DIRECT", "cannot remove members from a direct room", ErrCannotRemoveInDirect)
	}

	actor, err := s.repo.FindMember(ctx, roomID, actorID)
	if err != nil {
		if errors.Is(err, ErrNotRoomMember) {
			return apperr.Forbidden("NOT_ROOM_MEMBER", "user is not a member of this room", fmt.Errorf("room %s actor %s: %w", roomID, actorID, err))
		}
		return apperr.Internal("failed to load membership", fmt.Errorf("find actor room %s user %s: %w", roomID, actorID, err))
	}
	if actor.Role != RoleOwner {
		return apperr.Forbidden("NOT_ROOM_OWNER", "only the room owner can perform this action", ErrNotRoomOwner)
	}
	if actorID == targetUserID {
		return apperr.BadRequest("CANNOT_REMOVE_OWNER", "cannot remove the room owner", ErrCannotRemoveOwner)
	}

	if err := s.repo.RemoveMember(ctx, roomID, targetUserID); err != nil {
		if errors.Is(err, ErrTargetNotRoomMember) {
			return apperr.NotFound("TARGET_NOT_ROOM_MEMBER", "target user is not a member of this room", fmt.Errorf("room %s target %s: %w", roomID, targetUserID, err))
		}
		return apperr.Internal("failed to remove member", fmt.Errorf("remove member room %s target %s: %w", roomID, targetUserID, err))
	}

	if s.notifier != nil {
		memberIDs, err := s.repo.ListMemberIDs(ctx, roomID)
		if err == nil {
			recipients := append(memberIDs, targetUserID)
			s.notifier.SendToUsers(recipients, realtime.NewEvent(realtime.EventMemberRemoved, map[string]any{
				"room_id": roomID,
				"user_id": targetUserID,
			}))
		}
	}
	return nil
}
