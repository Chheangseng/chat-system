package message

import (
	"strconv"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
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
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(apperr.BadRequest("INVALID_ROOM_ID", "invalid roomId", err))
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
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(apperr.BadRequest("INVALID_ROOM_ID", "invalid roomId", err))
		return
	}

	var beforeID *uuid.UUID
	if beforeStr := c.Query("before"); beforeStr != "" {
		parsed, err := uuid.Parse(beforeStr)
		if err != nil {
			_ = c.Error(apperr.BadRequest("INVALID_CURSOR", "invalid before cursor UUID", err))
			return
		}
		beforeID = &parsed
	}

	limit := DefaultPageLimit
	if limitStr := c.Query("limit"); limitStr != "" {
		parsed, err := strconv.Atoi(limitStr)
		if err != nil || parsed <= 0 {
			_ = c.Error(apperr.BadRequest("INVALID_LIMIT", "invalid limit", err))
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
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(apperr.BadRequest("INVALID_ROOM_ID", "invalid roomId", err))
		return
	}

	messageID, err := uuid.Parse(c.Param("messageId"))
	if err != nil {
		_ = c.Error(apperr.BadRequest("INVALID_MESSAGE_ID", "invalid messageId", err))
		return
	}

	if err := h.service.DeleteMessage(c.Request.Context(), roomID, messageID, userID); err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}
