package room

import (
	"context"
	"errors"
	"strings"
	"time"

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
	if creatorID == targetUserID {
		return nil, ErrCannotChatWithSelf
	}

	exists, err := s.userChecker.Exists(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrTargetUserNotFound
	}

	directKey := BuildDirectKey(creatorID, targetUserID)
	if _, err := s.repo.FindDirectByKey(ctx, directKey); err == nil {
		return nil, ErrDirectRoomExists
	} else if !errors.Is(err, ErrRoomNotFound) {
		return nil, err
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
		return nil, err
	}

	if s.notifier != nil && createdInvite != nil {
		s.notifier.SendToUser(targetUserID, realtime.NewEvent(realtime.EventInviteReceived, createdInvite))
	}

	resp := toRoomResponse(rm)
	return &resp, nil
}

func (s *Service) CreateGroupRoom(ctx context.Context, creatorID uuid.UUID, req CreateGroupRoomRequest) (*RoomResponse, error) {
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
			return nil, err
		}
		if !exists {
			return nil, ErrTargetUserNotFound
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
		return nil, err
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
	rooms, err := s.repo.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]RoomResponse, 0, len(rooms))
	for i := range rooms {
		out = append(out, toRoomResponse(&rooms[i]))
	}
	return out, nil
}

func (s *Service) GetRoom(ctx context.Context, roomID, userID uuid.UUID) (*RoomResponse, error) {
	isMember, err := s.repo.IsMember(ctx, roomID, userID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, ErrNotRoomMember
	}

	rm, err := s.repo.FindByIDWithMembers(ctx, roomID)
	if err != nil {
		return nil, err
	}
	resp := toRoomResponse(rm)
	return &resp, nil
}

func (s *Service) LeaveRoom(ctx context.Context, roomID, userID uuid.UUID) error {
	member, err := s.repo.FindMember(ctx, roomID, userID)
	if err != nil {
		return err
	}
	if member.Role == RoleOwner {
		return ErrOwnerCannotLeave
	}

	if err := s.repo.RemoveMember(ctx, roomID, userID); err != nil {
		return err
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
	rm, err := s.repo.FindByID(ctx, roomID)
	if err != nil {
		return err
	}
	if rm.Type == RoomTypeDirect {
		return ErrCannotRemoveInDirect
	}

	actor, err := s.repo.FindMember(ctx, roomID, actorID)
	if err != nil {
		return err
	}
	if actor.Role != RoleOwner {
		return ErrNotRoomOwner
	}
	if actorID == targetUserID {
		return ErrCannotRemoveOwner
	}

	if err := s.repo.RemoveMember(ctx, roomID, targetUserID); err != nil {
		return err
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
