package message

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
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
	msg       *Message
	msgs      []Message
	deleted   bool
	gotSearch string
	gotLimit  int
}

func (s *stubMessageRepo) DB() *gorm.DB { return nil }

func (s *stubMessageRepo) ListByRoomCursor(_ context.Context, _ uuid.UUID, search string, _ *uuid.UUID, limit int) ([]Message, error) {
	s.gotSearch = search
	s.gotLimit = limit
	return s.msgs, nil
}

func (s *stubMessageRepo) FindByID(_ context.Context, _, _ uuid.UUID) (*Message, error) {
	return s.msg, nil
}

func (s *stubMessageRepo) ListReactionsByMessageIDs(_ context.Context, _ []uuid.UUID) (map[uuid.UUID][]ReactionSummary, error) {
	return map[uuid.UUID][]ReactionSummary{}, nil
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

type stubSenderNames struct {
	names   map[uuid.UUID]string
	gotIDs  []uuid.UUID
	callCnt int
}

func (s *stubSenderNames) FindDisplayNamesByIDs(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	s.callCnt++
	s.gotIDs = ids
	return s.names, nil
}

func TestSendMessageRejectsNonMemberAndEmpty(t *testing.T) {
	roomID := uuid.Must(uuid.NewV7())
	userID := uuid.Must(uuid.NewV7())

	svc := NewService(nil, stubMembership{isMember: false}, nil, nil)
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
	svc := NewService(repo, stubMembership{isMember: true}, nil, nil)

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

func TestListMessagesPassesTrimmedSearch(t *testing.T) {
	roomID := uuid.Must(uuid.NewV7())
	userID := uuid.Must(uuid.NewV7())
	msgID := uuid.Must(uuid.NewV7())

	repo := &stubMessageRepo{
		msgs: []Message{{RoomID: roomID, SenderID: userID, Content: "hello world"}},
	}
	repo.msgs[0].ID = msgID

	svc := NewService(repo, stubMembership{isMember: true}, nil, nil)
	resp, err := svc.ListMessages(context.Background(), roomID, userID, "  hello  ", nil, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.gotSearch != "hello" {
		t.Fatalf("expected trimmed search %q, got %q", "hello", repo.gotSearch)
	}
	if repo.gotLimit != 11 {
		t.Fatalf("expected limit+1 (11), got %d", repo.gotLimit)
	}
	if len(resp.Messages) != 1 || resp.Messages[0].Content != "hello world" {
		t.Fatalf("unexpected messages: %+v", resp.Messages)
	}
}

func TestListMessagesHandlerRejectsOversizedQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwtMgr := auth.NewJWTManager("test-secret-for-msg-handler", time.Hour)
	token, err := jwtMgr.Generate(uuid.Must(uuid.NewV7()), "tester")
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	r := gin.New()
	r.Use(httpx.ErrorHandlerMiddleware())
	r.Use(httpx.AuthMiddleware(jwtMgr))
	h := NewHandler(nil)
	r.GET("/rooms/:roomId/messages", h.ListMessages)

	roomID := uuid.Must(uuid.NewV7())
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/rooms/"+roomID.String()+"/messages?q="+strings.Repeat("a", 101), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestListMessagesPopulatesSenderNamesWithDeferredJoin(t *testing.T) {
	roomID := uuid.Must(uuid.NewV7())
	aliceID := uuid.Must(uuid.NewV7())
	deletedID := uuid.Must(uuid.NewV7())

	repo := &stubMessageRepo{
		msgs: []Message{
			{RoomID: roomID, SenderID: aliceID, Content: "first"},
			{RoomID: roomID, SenderID: aliceID, Content: "second"},
			{RoomID: roomID, SenderID: deletedID, Content: "third"},
		},
	}
	for i := range repo.msgs {
		repo.msgs[i].ID = uuid.Must(uuid.NewV7())
	}

	users := &stubSenderNames{
		names: map[uuid.UUID]string{
			aliceID: "Alice",
		},
	}

	svc := NewService(repo, stubMembership{isMember: true}, users, nil)
	resp, err := svc.ListMessages(context.Background(), roomID, aliceID, "", nil, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if users.callCnt != 1 {
		t.Fatalf("expected 1 batch lookup call, got %d", users.callCnt)
	}
	if len(users.gotIDs) != 2 {
		t.Fatalf("expected 2 deduplicated sender IDs, got %d", len(users.gotIDs))
	}
	if resp.Messages[0].SenderName != "Alice" || resp.Messages[1].SenderName != "Alice" {
		t.Fatalf("expected Alice for first two messages, got %q and %q", resp.Messages[0].SenderName, resp.Messages[1].SenderName)
	}
	if resp.Messages[2].SenderName != "Unknown" {
		t.Fatalf("expected Unknown fallback for missing user, got %q", resp.Messages[2].SenderName)
	}
}
