package message

import (
	"errors"
	"net/http"
	"strconv"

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
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid roomId")
		return
	}

	var req SendMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.service.SendMessage(c.Request.Context(), roomID, userID, req.Content)
	if err != nil {
		mapMessageError(c, err)
		return
	}
	httpx.JSON(c, http.StatusCreated, resp)
}

func (h *Handler) ListMessages(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid roomId")
		return
	}

	var beforeID *uuid.UUID
	if beforeStr := c.Query("before"); beforeStr != "" {
		parsed, err := uuid.Parse(beforeStr)
		if err != nil {
			httpx.Error(c, http.StatusBadRequest, "invalid before cursor UUID")
			return
		}
		beforeID = &parsed
	}

	limit := DefaultPageLimit
	if limitStr := c.Query("limit"); limitStr != "" {
		parsed, err := strconv.Atoi(limitStr)
		if err != nil || parsed <= 0 {
			httpx.Error(c, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = parsed
	}

	resp, err := h.service.ListMessages(c.Request.Context(), roomID, userID, beforeID, limit)
	if err != nil {
		mapMessageError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, resp)
}

func (h *Handler) DeleteMessage(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid roomId")
		return
	}

	messageID, err := uuid.Parse(c.Param("messageId"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid messageId")
		return
	}

	if err := h.service.DeleteMessage(c.Request.Context(), roomID, messageID, userID); err != nil {
		mapMessageError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, gin.H{"deleted": true})
}

func mapMessageError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrEmptyMessage),
		errors.Is(err, ErrMessageTooLong):
		httpx.Error(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, room.ErrNotRoomMember),
		errors.Is(err, ErrNotMessageSender):
		httpx.Error(c, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrMessageNotFound):
		httpx.Error(c, http.StatusNotFound, err.Error())
	default:
		httpx.Error(c, http.StatusInternalServerError, "message operation failed")
	}
}
