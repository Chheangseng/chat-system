package httpx

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	RequestIDKey       = "request_id"
	RequestIDHeader    = "X-Request-ID"
	maxRequestIDLength = 128
)

type Meta struct {
	RequestID string `json:"requestId,omitempty"`
	Timestamp string `json:"timestamp"`
}

type ErrorDetail struct {
	Details any `json:"details,omitempty"`
}

type Response[T any] struct {
	Success bool         `json:"success"`
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Data    T            `json:"data,omitempty"`
	Error   *ErrorDetail `json:"error,omitempty"`
	Meta    Meta         `json:"meta"`
}

type CursorData[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"nextCursor,omitempty"`
	HasMore    bool   `json:"hasMore"`
}

type CursorQuery struct {
	Before string `form:"before" binding:"omitempty,uuid"`
	Limit  int    `form:"limit" binding:"omitempty,min=1,max=100"`
}

// ParseBefore parses the optional cursor UUID safely without panicking.
func (q CursorQuery) ParseBefore() (*uuid.UUID, error) {
	if strings.TrimSpace(q.Before) == "" {
		return nil, nil
	}
	id, err := uuid.Parse(strings.TrimSpace(q.Before))
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// RequestIDMiddleware propagates a bounded incoming X-Request-ID or generates a UUID v7,
// storing it in Gin context for Meta.RequestID and echoing it in the response header.
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := strings.TrimSpace(c.GetHeader(RequestIDHeader))
		if reqID == "" || len(reqID) > maxRequestIDLength {
			if id, err := uuid.NewV7(); err == nil {
				reqID = id.String()
			} else {
				reqID = uuid.NewString()
			}
		}
		c.Set(RequestIDKey, reqID)
		c.Writer.Header().Set(RequestIDHeader, reqID)
		c.Next()
	}
}

func newMeta(c *gin.Context) Meta {
	reqID, _ := c.Get(RequestIDKey)
	idStr, _ := reqID.(string)
	return Meta{
		RequestID: idStr,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
}

func OK[T any](c *gin.Context, data T) {
	c.JSON(http.StatusOK, Response[T]{
		Success: true,
		Code:    "OK",
		Message: "success",
		Data:    data,
		Meta:    newMeta(c),
	})
}

func Created[T any](c *gin.Context, data T) {
	c.JSON(http.StatusCreated, Response[T]{
		Success: true,
		Code:    "CREATED",
		Message: "created",
		Data:    data,
		Meta:    newMeta(c),
	})
}
