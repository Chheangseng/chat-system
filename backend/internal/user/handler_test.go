package user

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/gin-gonic/gin"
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
