package invite

import (
	"context"
	"errors"
	"testing"

	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type stubUserChecker struct{ exists bool }

func (s stubUserChecker) Exists(_ context.Context, _ uuid.UUID) (bool, error) {
	return s.exists, nil
}

type stubRoomRepo struct {
	room.Repository
	rm     *room.Room
	member *room.RoomMember
}

func (s *stubRoomRepo) FindByID(_ context.Context, _ uuid.UUID) (*room.Room, error) {
	return s.rm, nil
}

func (s *stubRoomRepo) FindMember(_ context.Context, _, _ uuid.UUID) (*room.RoomMember, error) {
	return s.member, nil
}

type stubInviteRepo struct {
	Repository
	inv *RoomInvite
}

func (s *stubInviteRepo) FindByID(_ context.Context, _ uuid.UUID) (*RoomInvite, error) {
	return s.inv, nil
}

func (s *stubInviteRepo) Update(_ context.Context, inv *RoomInvite) error {
	s.inv = inv
	return nil
}

func (s *stubInviteRepo) DB() *gorm.DB { return nil }

func TestSendInviteGuards(t *testing.T) {
	ownerID := uuid.Must(uuid.NewV7())
	memberID := uuid.Must(uuid.NewV7())
	thirdID := uuid.Must(uuid.NewV7())
	roomID := uuid.Must(uuid.NewV7())

	t.Run("cannot invite self", func(t *testing.T) {
		svc := NewService(nil, nil, stubUserChecker{exists: true}, nil)
		_, err := svc.SendInvite(context.Background(), roomID, ownerID, ownerID)
		if !errors.Is(err, ErrCannotInviteSelf) {
			t.Fatalf("expected ErrCannotInviteSelf, got %v", err)
		}
	})

	t.Run("member cannot invite", func(t *testing.T) {
		rm := &room.Room{Type: room.RoomTypeGroup}
		rRepo := &stubRoomRepo{rm: rm, member: &room.RoomMember{UserID: memberID, Role: room.RoleMember}}
		svc := NewService(nil, rRepo, stubUserChecker{exists: true}, nil)

		_, err := svc.SendInvite(context.Background(), roomID, memberID, thirdID)
		if !errors.Is(err, room.ErrInsufficientRole) {
			t.Fatalf("expected room.ErrInsufficientRole, got %v", err)
		}
	})

	t.Run("direct room blocks third user invite", func(t *testing.T) {
		dk := room.BuildDirectKey(ownerID, memberID)
		rm := &room.Room{Type: room.RoomTypeDirect, DirectKey: &dk}
		rRepo := &stubRoomRepo{rm: rm, member: &room.RoomMember{UserID: ownerID, Role: room.RoleOwner}}
		svc := NewService(nil, rRepo, stubUserChecker{exists: true}, nil)

		_, err := svc.SendInvite(context.Background(), roomID, ownerID, thirdID)
		if !errors.Is(err, ErrDirectRoomInviteDenied) {
			t.Fatalf("expected ErrDirectRoomInviteDenied, got %v", err)
		}
	})
}

func TestDeclineInviteGuards(t *testing.T) {
	inviteeID := uuid.Must(uuid.NewV7())
	otherID := uuid.Must(uuid.NewV7())
	inviteID := uuid.Must(uuid.NewV7())

	t.Run("wrong user cannot decline", func(t *testing.T) {
		repo := &stubInviteRepo{inv: &RoomInvite{InviteeID: inviteeID, Status: StatusPending}}
		svc := NewService(repo, nil, nil, nil)

		_, err := svc.DeclineInvite(context.Background(), inviteID, otherID)
		if !errors.Is(err, ErrNotInviteRecipient) {
			t.Fatalf("expected ErrNotInviteRecipient, got %v", err)
		}
	})

	t.Run("cannot decline non-pending invite", func(t *testing.T) {
		repo := &stubInviteRepo{inv: &RoomInvite{InviteeID: inviteeID, Status: StatusAccepted}}
		svc := NewService(repo, nil, nil, nil)

		_, err := svc.DeclineInvite(context.Background(), inviteID, inviteeID)
		if !errors.Is(err, ErrInviteNotPending) {
			t.Fatalf("expected ErrInviteNotPending, got %v", err)
		}
	})

	t.Run("invitee can decline pending invite", func(t *testing.T) {
		repo := &stubInviteRepo{inv: &RoomInvite{InviteeID: inviteeID, Status: StatusPending}}
		svc := NewService(repo, nil, nil, nil)

		resp, err := svc.DeclineInvite(context.Background(), inviteID, inviteeID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.Status != StatusDeclined {
			t.Fatalf("expected status declined, got %s", resp.Status)
		}
		if resp.RespondedAt == nil {
			t.Fatal("expected RespondedAt to be set")
		}
	})
}

func TestInviteClampLimit(t *testing.T) {
	if got := ClampLimit(0); got != DefaultPageLimit {
		t.Fatalf("expected default %d, got %d", DefaultPageLimit, got)
	}
	if got := ClampLimit(-1); got != DefaultPageLimit {
		t.Fatalf("expected default %d, got %d", DefaultPageLimit, got)
	}
	if got := ClampLimit(15); got != 15 {
		t.Fatalf("expected 15, got %d", got)
	}
	if got := ClampLimit(250); got != MaxPageLimit {
		t.Fatalf("expected max %d, got %d", MaxPageLimit, got)
	}
}
