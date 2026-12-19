package user

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestUserDTOBounds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpx.ErrorHandlerMiddleware())
	h := NewHandler(nil)
	r.POST("/register", h.Register)
	r.POST("/login", h.Login)

	t.Run("rejects oversized username in RegisterRequest", func(t *testing.T) {
		body := `{"username":"` + strings.Repeat("a", 51) + `","email":"a@example.com","password":"password123"}`
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	})

	t.Run("rejects oversized username in LoginRequest", func(t *testing.T) {
		body := `{"username":"` + strings.Repeat("a", 51) + `","password":"password123"}`
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	})

	t.Run("rejects oversized password in LoginRequest", func(t *testing.T) {
		body := `{"username":"alice","password":"` + strings.Repeat("p", 73) + `"}`
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	})
}

type fakeUserRepo struct {
	users map[uuid.UUID]*User
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{users: make(map[uuid.UUID]*User)}
}

func (f *fakeUserRepo) Create(_ context.Context, u *User) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	now := time.Now().UTC()
	u.CreatedAt = now
	u.UpdatedAt = now
	cp := *u
	f.users[u.ID] = &cp
	return nil
}

func (f *fakeUserRepo) Update(_ context.Context, u *User) error {
	cp := *u
	f.users[u.ID] = &cp
	return nil
}

func (f *fakeUserRepo) FindByID(_ context.Context, id uuid.UUID) (*User, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, ErrUserNotFound
	}
	cp := *u
	return &cp, nil
}

func (f *fakeUserRepo) FindByIdentifier(_ context.Context, identifier string) (*User, error) {
	for _, u := range f.users {
		if u.Email == identifier || u.Username == identifier {
			cp := *u
			return &cp, nil
		}
	}
	return nil, ErrUserNotFound
}

func (f *fakeUserRepo) FindExistingIDs(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]struct{}, error) {
	out := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := f.users[id]; ok {
			out[id] = struct{}{}
		}
	}
	return out, nil
}

func (f *fakeUserRepo) ExistsByUsernameOrEmail(_ context.Context, username, email string) (bool, error) {
	for _, u := range f.users {
		if u.Username == username || u.Email == email {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeUserRepo) ExistsByUsernameOrEmailExcludingID(_ context.Context, excludeID uuid.UUID, username, email *string) (bool, error) {
	for _, u := range f.users {
		if u.ID == excludeID {
			continue
		}
		if username != nil && u.Username == *username {
			return true, nil
		}
		if email != nil && u.Email == *email {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeUserRepo) ExistsByID(_ context.Context, id uuid.UUID) (bool, error) {
	_, ok := f.users[id]
	return ok, nil
}

func (f *fakeUserRepo) FindDisplayNamesByIDs(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(ids))
	for _, id := range ids {
		if u, ok := f.users[id]; ok {
			if u.Name != nil && strings.TrimSpace(*u.Name) != "" {
				out[id] = strings.TrimSpace(*u.Name)
			} else {
				out[id] = u.Username
			}
		}
	}
	return out, nil
}

func (f *fakeUserRepo) List(_ context.Context, search string, beforeID *uuid.UUID, limit int) ([]User, error) {
	items := make([]User, 0, len(f.users))
	q := strings.ToLower(search)
	for _, u := range f.users {
		if q != "" {
			nameMatch := u.Name != nil && strings.Contains(strings.ToLower(*u.Name), q)
			emailMatch := strings.Contains(strings.ToLower(u.Email), q)
			if !nameMatch && !emailMatch {
				continue
			}
		}
		if beforeID != nil && *beforeID != uuid.Nil && u.ID.String() >= beforeID.String() {
			continue
		}
		items = append(items, *u)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].ID.String() > items[j].ID.String()
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func setupAuthUserRouter(repo Repository) (*gin.Engine, *auth.JWTManager) {
	gin.SetMode(gin.TestMode)
	jwtMgr := auth.NewJWTManager("test-secret-key-32-chars-minimum!!", time.Hour)
	svc := NewService(repo, jwtMgr)
	h := NewHandler(svc)

	r := gin.New()
	r.Use(httpx.ErrorHandlerMiddleware())
	protected := r.Group("/api/v1")
	protected.Use(httpx.AuthMiddleware(jwtMgr))
	protected.GET("/users", h.ListUsers)
	protected.PATCH("/users/me", h.UpdateMe)
	return r, jwtMgr
}

func TestUpdateMe(t *testing.T) {
	repo := newFakeUserRepo()
	aliceName := "Alice"
	alice := &User{Username: "alice", Name: &aliceName, Email: "alice@example.com", PasswordHash: "x"}
	bob := &User{Username: "bob", Email: "bob@example.com", PasswordHash: "x"}
	_ = repo.Create(context.Background(), alice)
	_ = repo.Create(context.Background(), bob)

	r, jwtMgr := setupAuthUserRouter(repo)
	token, err := jwtMgr.Generate(alice.ID, alice.Username)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	t.Run("rejects empty update body", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("rejects duplicate username with 409", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(`{"username":"bob"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("updates name and clears nullable name when empty", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(`{"name":"Alice Wonder"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
		}
		var resp httpx.Response[UserResponse]
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.Data.Name == nil || *resp.Data.Name != "Alice Wonder" {
			t.Fatalf("expected name Alice Wonder, got %v", resp.Data.Name)
		}

		// Clear nullable name with empty string
		w2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(`{"name":""}`))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w2, req2)

		if w2.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", w2.Code, w2.Body.String())
		}
		var resp2 httpx.Response[UserResponse]
		if err := json.Unmarshal(w2.Body.Bytes(), &resp2); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp2.Data.Name != nil {
			t.Fatalf("expected nil name, got %v", *resp2.Data.Name)
		}
	})
}

func TestListUsers(t *testing.T) {
	repo := newFakeUserRepo()
	n1, n2 := "Alice Smith", "Bob Jones"
	u1 := &User{Username: "alice", Name: &n1, Email: "alice@example.com", PasswordHash: "x"}
	u2 := &User{Username: "bob", Name: &n2, Email: "bob@example.com", PasswordHash: "x"}
	u3 := &User{Username: "charlie", Name: nil, Email: "charlie@example.com", PasswordHash: "x"}
	_ = repo.Create(context.Background(), u1)
	_ = repo.Create(context.Background(), u2)
	_ = repo.Create(context.Background(), u3)

	r, jwtMgr := setupAuthUserRouter(repo)
	token, _ := jwtMgr.Generate(u1.ID, u1.Username)

	t.Run("paginates, includes email, and omits username", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/users?limit=2", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
		}
		raw := w.Body.String()
		if !strings.Contains(raw, `"email"`) {
			t.Fatalf("expected email to be projected, got %s", raw)
		}
		if strings.Contains(raw, `"username"`) {
			t.Fatalf("expected username to be omitted, got %s", raw)
		}

		var resp httpx.Response[httpx.CursorData[PublicUserResponse]]
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(resp.Data.Items) != 2 || !resp.Data.HasMore || resp.Data.NextCursor == "" {
			t.Fatalf("unexpected page 1: %+v", resp.Data)
		}

		// Second page
		w2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodGet, "/api/v1/users?limit=2&before="+resp.Data.NextCursor, nil)
		req2.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w2, req2)

		var resp2 httpx.Response[httpx.CursorData[PublicUserResponse]]
		if err := json.Unmarshal(w2.Body.Bytes(), &resp2); err != nil {
			t.Fatalf("unmarshal page 2: %v", err)
		}
		if len(resp2.Data.Items) != 1 || resp2.Data.HasMore {
			t.Fatalf("unexpected page 2: %+v", resp2.Data)
		}
	})

	t.Run("filters by q on name or email", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/users?q=smith", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		var resp httpx.Response[httpx.CursorData[PublicUserResponse]]
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(resp.Data.Items) != 1 || resp.Data.Items[0].ID != u1.ID {
			t.Fatalf("expected only Alice, got %+v", resp.Data.Items)
		}

		wEmail := httptest.NewRecorder()
		reqEmail := httptest.NewRequest(http.MethodGet, "/api/v1/users?q=charlie@example", nil)
		reqEmail.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(wEmail, reqEmail)

		if wEmail.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", wEmail.Code)
		}
		var respEmail httpx.Response[httpx.CursorData[PublicUserResponse]]
		if err := json.Unmarshal(wEmail.Body.Bytes(), &respEmail); err != nil {
			t.Fatalf("unmarshal email search: %v", err)
		}
		if len(respEmail.Data.Items) != 1 || respEmail.Data.Items[0].ID != u3.ID {
			t.Fatalf("expected only Charlie, got %+v", respEmail.Data.Items)
		}
	})
}
