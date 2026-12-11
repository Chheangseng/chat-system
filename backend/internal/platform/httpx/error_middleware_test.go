package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestSuccessResponsesAndRequestID(t *testing.T) {
	r := gin.New()
	r.Use(RequestIDMiddleware(), ErrorHandlerMiddleware())
	r.GET("/ok", func(c *gin.Context) {
		OK(c, map[string]string{"hello": "world"})
	})
	r.POST("/created", func(c *gin.Context) {
		Created(c, map[string]string{"id": "123"})
	})

	t.Run("OK envelope with generated requestId and UTC timestamp", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/ok", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		var resp Response[map[string]string]
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !resp.Success || resp.Code != "OK" || resp.Message != "success" {
			t.Fatalf("unexpected envelope: %+v", resp)
		}
		if resp.Data["hello"] != "world" {
			t.Fatalf("unexpected data: %+v", resp.Data)
		}
		if resp.Meta.RequestID == "" {
			t.Fatal("expected Meta.RequestID to be set")
		}
		if _, err := time.Parse(time.RFC3339, resp.Meta.Timestamp); err != nil {
			t.Fatalf("expected RFC3339 timestamp, got %q: %v", resp.Meta.Timestamp, err)
		}
	})

	t.Run("Created envelope propagates X-Request-ID", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/created", nil)
		req.Header.Set(RequestIDHeader, "req-custom-42")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", w.Code)
		}
		var resp Response[map[string]string]
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !resp.Success || resp.Code != "CREATED" || resp.Meta.RequestID != "req-custom-42" {
			t.Fatalf("unexpected envelope: %+v", resp)
		}
	})
}

func TestErrorHandlerMiddleware(t *testing.T) {
	t.Run("handles 4xx AppError", func(t *testing.T) {
		r := gin.New()
		r.Use(RequestIDMiddleware(), ErrorHandlerMiddleware())
		r.GET("/test", func(c *gin.Context) {
			_ = c.Error(apperr.NotFound("ROOM_NOT_FOUND", "room not found", errors.New("db row missing")))
		})

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", w.Code)
		}
		var resp Response[any]
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if resp.Success || resp.Code != "ROOM_NOT_FOUND" || resp.Message != "room not found" {
			t.Fatalf("unexpected error response: %+v", resp)
		}
		if resp.Meta.RequestID == "" || resp.Meta.Timestamp == "" {
			t.Fatalf("expected meta fields to be populated: %+v", resp.Meta)
		}
	})

	t.Run("sanitizes 5xx AppError and unhandled errors", func(t *testing.T) {
		r := gin.New()
		r.Use(RequestIDMiddleware(), ErrorHandlerMiddleware())
		r.GET("/internal", func(c *gin.Context) {
			_ = c.Error(apperr.Internal("secret db detail", errors.New("pq: password auth failed")))
		})
		r.GET("/raw", func(c *gin.Context) {
			_ = c.Error(errors.New("raw internal panic detail"))
		})

		for _, path := range []string{"/internal", "/raw"} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, path, nil)
			r.ServeHTTP(w, req)

			if w.Code != http.StatusInternalServerError {
				t.Fatalf("%s: expected 500, got %d", path, w.Code)
			}
			var resp Response[any]
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("%s: unmarshal response: %v", path, err)
			}
			if resp.Success || resp.Code != "INTERNAL_ERROR" || resp.Message != "an unexpected internal error occurred" {
				t.Fatalf("%s: expected sanitized message, got %+v", path, resp)
			}
		}
	})

	t.Run("normalizes validator.ValidationErrors to 400 with error.details", func(t *testing.T) {
		type payload struct {
			Email string `json:"email" binding:"required,email"`
		}
		r := gin.New()
		r.Use(RequestIDMiddleware(), ErrorHandlerMiddleware())
		r.POST("/validate", func(c *gin.Context) {
			var p payload
			if err := c.ShouldBindJSON(&p); err != nil {
				_ = c.Error(err)
				return
			}
			OK(c, p)
		})

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/validate", bytes.NewBufferString(`{"email":"not-an-email"}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
		var resp Response[any]
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if resp.Success || resp.Code != "VALIDATION_ERROR" || resp.Error == nil {
			t.Fatalf("unexpected validation error response: %+v", resp)
		}
		details, ok := resp.Error.Details.([]any)
		if !ok || len(details) != 1 {
			t.Fatalf("expected 1 validation field detail, got %+v", resp.Error.Details)
		}
	})

	t.Run("does not overwrite already written response", func(t *testing.T) {
		r := gin.New()
		r.Use(RequestIDMiddleware(), ErrorHandlerMiddleware())
		r.GET("/written", func(c *gin.Context) {
			Created(c, gin.H{"ok": true})
			_ = c.Error(errors.New("late error"))
		})

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/written", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", w.Code)
		}
	})
}
