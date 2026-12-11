package message

import (
	"strconv"

	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) SendMessage(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(room.InvalidRoomID(err))
		return
	}

	var req SendMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}

	resp, err := h.service.SendMessage(c.Request.Context(), roomID, userID, req.Content)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.Created(c, resp)
}

func (h *Handler) ListMessages(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(room.InvalidRoomID(err))
		return
	}

	var beforeID *uuid.UUID
	if beforeStr := c.Query("before"); beforeStr != "" {
		parsed, err := uuid.Parse(beforeStr)
		if err != nil {
			_ = c.Error(InvalidCursor(err))
			return
		}
		beforeID = &parsed
	}

	limit := DefaultPageLimit
	if limitStr := c.Query("limit"); limitStr != "" {
		parsed, err := strconv.Atoi(limitStr)
		if err != nil || parsed <= 0 {
			_ = c.Error(InvalidLimit(err))
			return
		}
		limit = parsed
	}

	resp, err := h.service.ListMessages(c.Request.Context(), roomID, userID, beforeID, limit)
	if err != nil {
		_ = c.Error(err)
		return
	}

	var nextCursor string
	if resp.NextCursor != nil {
		nextCursor = resp.NextCursor.String()
	}
	httpx.OK(c, httpx.CursorData[MessageResponse]{
		Items:      resp.Messages,
		NextCursor: nextCursor,
		HasMore:    resp.HasMore,
	})
}

func (h *Handler) DeleteMessage(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(room.InvalidRoomID(err))
		return
	}

	messageID, err := uuid.Parse(c.Param("messageId"))
	if err != nil {
		_ = c.Error(InvalidMessageID(err))
		return
	}

	if err := h.service.DeleteMessage(c.Request.Context(), roomID, messageID, userID); err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}
