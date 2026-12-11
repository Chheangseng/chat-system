package message

import (
	"context"
	"errors"
	"testing"

	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/google/uuid"
)

type stubMembership struct {
	isMember bool
}

func (s stubMembership) IsMember(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return s.isMember, nil
}

func (s stubMembership) ListMemberIDs(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

type stubMessageRepo struct {
	Repository
	msg     *Message
	deleted bool
}

func (s *stubMessageRepo) FindByID(_ context.Context, _, _ uuid.UUID) (*Message, error) {
	return s.msg, nil
}

func (s *stubMessageRepo) SoftDelete(_ context.Context, _, _ uuid.UUID) error {
	s.deleted = true
	return nil
}

func TestClampLimit(t *testing.T) {
	if got := ClampLimit(0); got != DefaultPageLimit {
		t.Fatalf("expected %d, got %d", DefaultPageLimit, got)
	}
	if got := ClampLimit(-5); got != DefaultPageLimit {
		t.Fatalf("expected %d, got %d", DefaultPageLimit, got)
	}
	if got := ClampLimit(25); got != 25 {
		t.Fatalf("expected 25, got %d", got)
	}
	if got := ClampLimit(999); got != MaxPageLimit {
		t.Fatalf("expected %d, got %d", MaxPageLimit, got)
	}
}

func TestSendMessageRejectsNonMemberAndEmpty(t *testing.T) {
	roomID := uuid.Must(uuid.NewV7())
	userID := uuid.Must(uuid.NewV7())

	svc := NewService(nil, stubMembership{isMember: false}, nil)
	if _, err := svc.SendMessage(context.Background(), roomID, userID, "   "); !errors.Is(err, ErrEmptyMessage) {
		t.Fatalf("expected ErrEmptyMessage, got %v", err)
	}
	if _, err := svc.SendMessage(context.Background(), roomID, userID, "hello"); !errors.Is(err, room.ErrNotRoomMember) {
		t.Fatalf("expected room.ErrNotRoomMember, got %v", err)
	}
}

func TestDeleteMessageSenderOnly(t *testing.T) {
	roomID := uuid.Must(uuid.NewV7())
	msgID := uuid.Must(uuid.NewV7())
	senderID := uuid.Must(uuid.NewV7())
	otherID := uuid.Must(uuid.NewV7())

	repo := &stubMessageRepo{msg: &Message{RoomID: roomID, SenderID: senderID, Content: "hi"}}
	svc := NewService(repo, stubMembership{isMember: true}, nil)

	if err := svc.DeleteMessage(context.Background(), roomID, msgID, otherID); !errors.Is(err, ErrNotMessageSender) {
		t.Fatalf("expected ErrNotMessageSender, got %v", err)
	}
	if err := svc.DeleteMessage(context.Background(), roomID, msgID, senderID); err != nil {
		t.Fatalf("expected nil error for sender delete, got %v", err)
	}
	if !repo.deleted {
		t.Fatal("expected message to be soft-deleted")
	}
}
