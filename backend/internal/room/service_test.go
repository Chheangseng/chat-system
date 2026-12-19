package room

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
	"github.com/gin-gonic/gin"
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

func TestRoomClampLimit(t *testing.T) {
	if got := ClampLimit(0); got != DefaultPageLimit {
		t.Fatalf("expected default %d, got %d", DefaultPageLimit, got)
	}
	if got := ClampLimit(-1); got != DefaultPageLimit {
		t.Fatalf("expected default %d, got %d", DefaultPageLimit, got)
	}
	if got := ClampLimit(10); got != 10 {
		t.Fatalf("expected 10, got %d", got)
	}
	if got := ClampLimit(500); got != MaxPageLimit {
		t.Fatalf("expected max %d, got %d", MaxPageLimit, got)
	}
}

type stubRoomRepo struct {
	Repository
	rooms       []RoomWithUnread
	gotSearch   string
	gotRoomType string
	gotLimit    int
}

func (s *stubRoomRepo) ListByUserID(_ context.Context, _ uuid.UUID, search, roomType string, _ *uuid.UUID, limit int) ([]RoomWithUnread, error) {
	s.gotSearch = search
	s.gotRoomType = roomType
	s.gotLimit = limit
	return s.rooms, nil
}

func TestListMyRoomsPassesTrimmedSearch(t *testing.T) {
	repo := &stubRoomRepo{
		rooms: []RoomWithUnread{
			{Room: Room{Type: RoomTypeGroup, Name: "Engineering"}, UnreadCount: 3},
		},
	}
	repo.rooms[0].ID = uuid.Must(uuid.NewV7())

	svc := NewService(repo, nil, nil, nil)
	resp, err := svc.ListMyRooms(context.Background(), uuid.Must(uuid.NewV7()), "  eng  ", "", nil, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.gotSearch != "eng" {
		t.Fatalf("expected trimmed search %q, got %q", "eng", repo.gotSearch)
	}
	if repo.gotRoomType != "" {
		t.Fatalf("expected empty roomType for default, got %q", repo.gotRoomType)
	}
	if repo.gotLimit != 11 {
		t.Fatalf("expected limit+1 (11), got %d", repo.gotLimit)
	}
	if len(resp.Rooms) != 1 || resp.Rooms[0].Name != "Engineering" {
		t.Fatalf("unexpected rooms: %+v", resp.Rooms)
	}
}

func TestListMyRoomsRoomTypeFilter(t *testing.T) {
	repo := &stubRoomRepo{}
	svc := NewService(repo, nil, nil, nil)
	uid := uuid.Must(uuid.NewV7())

	for _, tc := range []struct {
		input string
		want  string
	}{
		{input: "", want: ""},
		{input: "all", want: ""},
		{input: "direct", want: "direct"},
		{input: "group", want: "group"},
	} {
		if _, err := svc.ListMyRooms(context.Background(), uid, "", tc.input, nil, 10); err != nil {
			t.Fatalf("input %q: unexpected error: %v", tc.input, err)
		}
		if repo.gotRoomType != tc.want {
			t.Fatalf("input %q: expected roomType %q, got %q", tc.input, tc.want, repo.gotRoomType)
		}
	}
}

func TestListRoomsHandlerRejectsOversizedQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwtMgr := auth.NewJWTManager("test-secret-for-room-handler", time.Hour)
	token, err := jwtMgr.Generate(uuid.Must(uuid.NewV7()), "tester")
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	r := gin.New()
	r.Use(httpx.ErrorHandlerMiddleware())
	r.Use(httpx.AuthMiddleware(jwtMgr))
	h := NewHandler(nil)
	r.GET("/rooms", h.ListMyRooms)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/rooms?q="+strings.Repeat("a", 101), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	t.Run("rejects invalid type filter", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/rooms?type=invalid", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	})
}
