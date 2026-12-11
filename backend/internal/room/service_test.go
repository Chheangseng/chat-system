package room

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestBuildDirectKeySymmetry(t *testing.T) {
	a := uuid.Must(uuid.NewV7())
	b := uuid.Must(uuid.NewV7())

	k1 := BuildDirectKey(a, b)
	k2 := BuildDirectKey(b, a)
	if k1 != k2 {
		t.Fatalf("expected symmetric direct keys, got %q and %q", k1, k2)
	}
}

func TestCreateDirectRoomRejectsSelf(t *testing.T) {
	svc := NewService(nil, nil, nil, nil)
	uid := uuid.Must(uuid.NewV7())

	_, err := svc.CreateDirectRoom(context.Background(), uid, uid)
	if !errors.Is(err, ErrCannotChatWithSelf) {
		t.Fatalf("expected ErrCannotChatWithSelf, got %v", err)
	}
}
