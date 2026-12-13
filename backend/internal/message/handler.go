package message

import (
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

// SendMessage godoc
//
//	@Summary		Send a message to a room
//	@Tags			messages
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			roomId	path		string				true	"Room ID (UUID)"
//	@Param			body	body		SendMessageRequest	true	"Message"
//	@Success		201		{object}	httpx.Response[MessageResponse]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Failure		403		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/{roomId}/messages [post]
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

// ListMessages godoc
//
//	@Summary		List messages in a room
//	@Tags			messages
//	@Produce		json
//	@Security		BearerAuth
//	@Param			roomId	path		string	true	"Room ID (UUID)"
//	@Param			before	query		string	false	"Cursor (UUID)"
//	@Param			limit	query		int		false	"Page size (1-100)"
//	@Param			q		query		string	false	"Filter by message content (case-insensitive substring)"
//	@Success		200		{object}	httpx.Response[httpx.CursorData[MessageResponse]]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Failure		403		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/{roomId}/messages [get]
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

	var beforeID *uuid.UUID
	if query.Before != "" {
		parsed := uuid.MustParse(query.Before)
		beforeID = &parsed
	}

	limit := query.Limit
	if limit == 0 {
		limit = DefaultPageLimit
	}

	resp, err := h.service.ListMessages(c.Request.Context(), roomID, userID, query.Q, beforeID, limit)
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

// UpdateMessage godoc
//
//	@Summary		Edit a message (author only)
//	@Tags			messages
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			roomId		path		string					true	"Room ID (UUID)"
//	@Param			messageId	path		string					true	"Message ID (UUID)"
//	@Param			body		body		UpdateMessageRequest	true	"New content"
//	@Success		200			{object}	httpx.Response[MessageResponse]
//	@Failure		400			{object}	httpx.ErrorResponse
//	@Failure		401			{object}	httpx.ErrorResponse
//	@Failure		403			{object}	httpx.ErrorResponse
//	@Failure		404			{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/{roomId}/messages/{messageId} [patch]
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

// DeleteMessage godoc
//
//	@Summary		Delete a message (author only)
//	@Tags			messages
//	@Produce		json
//	@Security		BearerAuth
//	@Param			roomId		path		string	true	"Room ID (UUID)"
//	@Param			messageId	path		string	true	"Message ID (UUID)"
//	@Success		200			{object}	httpx.Response[map[string]bool]
//	@Failure		400			{object}	httpx.ErrorResponse
//	@Failure		401			{object}	httpx.ErrorResponse
//	@Failure		403			{object}	httpx.ErrorResponse
//	@Failure		404			{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/{roomId}/messages/{messageId} [delete]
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
