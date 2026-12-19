package message

import (
	"strings"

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
	if req.ClientMsgID == "" {
		req.ClientMsgID = strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	}

	resp, err := h.service.SendMessageWithOptions(c.Request.Context(), roomID, userID, req)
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

	var query ListMessagesQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		_ = c.Error(err)
		return
	}

	beforeID, err := query.ParseBefore()
	if err != nil {
		_ = c.Error(InvalidCursor(err))
		return
	}

	limit := query.Limit
	if limit == 0 {
		limit = DefaultPageLimit
	}

	resp, err := h.service.ListMessagesWithSeq(c.Request.Context(), roomID, userID, query.Q, beforeID, query.BeforeSeq, limit)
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

func (h *Handler) SyncMessages(c *gin.Context) {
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
	var query SyncMessagesQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		_ = c.Error(err)
		return
	}
	resp, err := h.service.SyncSinceSeq(c.Request.Context(), roomID, userID, query.LastSeenSeq, query.Limit)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) UpdateMessage(c *gin.Context) {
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

	var req UpdateMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}

	resp, err := h.service.UpdateMessage(c.Request.Context(), roomID, messageID, userID, req.Content)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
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

func (h *Handler) AddReaction(c *gin.Context) {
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
	var req ReactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}
	if req.ClientKey == "" {
		req.ClientKey = strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	}
	summary, err := h.service.AddReaction(c.Request.Context(), roomID, messageID, userID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, gin.H{"reactions": summary})
}

func (h *Handler) RemoveReaction(c *gin.Context) {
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
	emoji := c.Param("emoji")
	summary, err := h.service.RemoveReaction(c.Request.Context(), roomID, messageID, userID, emoji)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, gin.H{"reactions": summary})
}
