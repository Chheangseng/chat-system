package invite

import (
	"context"
	"time"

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
	if inviterID == inviteeID {
		return nil, ErrCannotInviteSelf
	}

	rm, err := s.roomRepo.FindByID(ctx, roomID)
	if err != nil {
		return nil, err
	}

	inviter, err := s.roomRepo.FindMember(ctx, roomID, inviterID)
	if err != nil {
		return nil, err
	}
	if inviter.Role != room.RoleOwner {
		return nil, room.ErrNotRoomOwner
	}

	// For 1-on-1 rooms, only the original pair defined by DirectKey is allowed.
	if rm.Type == room.RoomTypeDirect {
		if rm.DirectKey == nil || *rm.DirectKey != room.BuildDirectKey(inviterID, inviteeID) {
			return nil, ErrDirectRoomInviteDenied
		}
	}

	exists, err := s.userChecker.Exists(ctx, inviteeID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrInviteeNotFound
	}

	isMember, err := s.roomRepo.IsMember(ctx, roomID, inviteeID)
	if err != nil {
		return nil, err
	}
	if isMember {
		return nil, ErrAlreadyRoomMember
	}

	hasPending, err := s.repo.HasPendingInvite(ctx, roomID, inviteeID)
	if err != nil {
		return nil, err
	}
	if hasPending {
		return nil, ErrInviteAlreadyPending
	}

	inv := &RoomInvite{
		RoomID:    roomID,
		InviterID: inviterID,
		InviteeID: inviteeID,
		Status:    StatusPending,
	}
	if err := s.repo.Create(ctx, inv); err != nil {
		return nil, err
	}

	resp := toInviteResponse(inv)
	if s.notifier != nil {
		s.notifier.SendToUser(inviteeID, realtime.NewEvent(realtime.EventInviteReceived, resp))
	}
	return &resp, nil
}

func (s *Service) ListMyPendingInvites(ctx context.Context, userID uuid.UUID) ([]InviteResponse, error) {
	invites, err := s.repo.ListPendingByInvitee(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]InviteResponse, 0, len(invites))
	for i := range invites {
		out = append(out, toInviteResponse(&invites[i]))
	}
	return out, nil
}

func (s *Service) ListRoomInvites(ctx context.Context, roomID, actorID uuid.UUID) ([]InviteResponse, error) {
	member, err := s.roomRepo.FindMember(ctx, roomID, actorID)
	if err != nil {
		return nil, err
	}
	if member.Role != room.RoleOwner {
		return nil, room.ErrNotRoomOwner
	}

	invites, err := s.repo.ListByRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	out := make([]InviteResponse, 0, len(invites))
	for i := range invites {
		out = append(out, toInviteResponse(&invites[i]))
	}
	return out, nil
}

func (s *Service) AcceptInvite(ctx context.Context, inviteID, userID uuid.UUID) (*InviteResponse, error) {
	inv, err := s.repo.FindByID(ctx, inviteID)
	if err != nil {
		return nil, err
	}
	if inv.InviteeID != userID {
		return nil, ErrNotInviteRecipient
	}
	if inv.Status != StatusPending {
		return nil, ErrInviteNotPending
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
		return nil, err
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
	inv, err := s.repo.FindByID(ctx, inviteID)
	if err != nil {
		return nil, err
	}
	if inv.InviteeID != userID {
		return nil, ErrNotInviteRecipient
	}
	if inv.Status != StatusPending {
		return nil, ErrInviteNotPending
	}

	now := time.Now().UTC()
	inv.Status = StatusDeclined
	inv.RespondedAt = &now

	if err := s.repo.Update(ctx, inv); err != nil {
		return nil, err
	}

	resp := toInviteResponse(inv)
	return &resp, nil
}

func (s *Service) RevokeInvite(ctx context.Context, inviteID, actorID uuid.UUID) (*InviteResponse, error) {
	inv, err := s.repo.FindByID(ctx, inviteID)
	if err != nil {
		return nil, err
	}

	member, err := s.roomRepo.FindMember(ctx, inv.RoomID, actorID)
	if err != nil {
		return nil, err
	}
	if member.Role != room.RoleOwner {
		return nil, room.ErrNotRoomOwner
	}
	if inv.Status != StatusPending {
		return nil, ErrInviteNotPending
	}

	now := time.Now().UTC()
	inv.Status = StatusRevoked
	inv.RespondedAt = &now

	if err := s.repo.Update(ctx, inv); err != nil {
		return nil, err
	}

	resp := toInviteResponse(inv)
	return &resp, nil
}
