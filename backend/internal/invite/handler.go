package invite

import (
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

func (h *Handler) SendInvite(c *gin.Context) {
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

	var req CreateInviteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}

	resp, err := h.service.SendInvite(c.Request.Context(), roomID, userID, req.InviteeID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.Created(c, resp)
}

func (h *Handler) ListRoomInvites(c *gin.Context) {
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

	resp, err := h.service.ListRoomInvites(c.Request.Context(), roomID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) ListMyPendingInvites(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	resp, err := h.service.ListMyPendingInvites(c.Request.Context(), userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) AcceptInvite(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	inviteID, err := uuid.Parse(c.Param("inviteId"))
	if err != nil {
		_ = c.Error(apperr.BadRequest("INVALID_INVITE_ID", "invalid inviteId", err))
		return
	}

	resp, err := h.service.AcceptInvite(c.Request.Context(), inviteID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) DeclineInvite(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	inviteID, err := uuid.Parse(c.Param("inviteId"))
	if err != nil {
		_ = c.Error(apperr.BadRequest("INVALID_INVITE_ID", "invalid inviteId", err))
		return
	}

	resp, err := h.service.DeclineInvite(c.Request.Context(), inviteID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) RevokeInvite(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	inviteID, err := uuid.Parse(c.Param("inviteId"))
	if err != nil {
		_ = c.Error(apperr.BadRequest("INVALID_INVITE_ID", "invalid inviteId", err))
		return
	}

	resp, err := h.service.RevokeInvite(c.Request.Context(), inviteID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}
