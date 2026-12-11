package invite

import (
	"errors"
	"net/http"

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

func (h *Handler) SendInvite(c *gin.Context) {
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

	var req CreateInviteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.service.SendInvite(c.Request.Context(), roomID, userID, req.InviteeID)
	if err != nil {
		mapInviteError(c, err)
		return
	}
	httpx.JSON(c, http.StatusCreated, resp)
}

func (h *Handler) ListRoomInvites(c *gin.Context) {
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

	resp, err := h.service.ListRoomInvites(c.Request.Context(), roomID, userID)
	if err != nil {
		mapInviteError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, resp)
}

func (h *Handler) ListMyPendingInvites(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	resp, err := h.service.ListMyPendingInvites(c.Request.Context(), userID)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "failed to list invites")
		return
	}
	httpx.JSON(c, http.StatusOK, resp)
}

func (h *Handler) AcceptInvite(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	inviteID, err := uuid.Parse(c.Param("inviteId"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid inviteId")
		return
	}

	resp, err := h.service.AcceptInvite(c.Request.Context(), inviteID, userID)
	if err != nil {
		mapInviteError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, resp)
}

func (h *Handler) DeclineInvite(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	inviteID, err := uuid.Parse(c.Param("inviteId"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid inviteId")
		return
	}

	resp, err := h.service.DeclineInvite(c.Request.Context(), inviteID, userID)
	if err != nil {
		mapInviteError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, resp)
}

func (h *Handler) RevokeInvite(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	inviteID, err := uuid.Parse(c.Param("inviteId"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid inviteId")
		return
	}

	resp, err := h.service.RevokeInvite(c.Request.Context(), inviteID, userID)
	if err != nil {
		mapInviteError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, resp)
}

func mapInviteError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrCannotInviteSelf),
		errors.Is(err, ErrDirectRoomInviteDenied),
		errors.Is(err, ErrInviteNotPending):
		httpx.Error(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, room.ErrNotRoomMember),
		errors.Is(err, room.ErrNotRoomOwner),
		errors.Is(err, ErrNotInviteRecipient):
		httpx.Error(c, http.StatusForbidden, err.Error())
	case errors.Is(err, room.ErrRoomNotFound),
		errors.Is(err, ErrInviteNotFound),
		errors.Is(err, ErrInviteeNotFound):
		httpx.Error(c, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrAlreadyRoomMember),
		errors.Is(err, ErrInviteAlreadyPending):
		httpx.Error(c, http.StatusConflict, err.Error())
	default:
		httpx.Error(c, http.StatusInternalServerError, "invite operation failed")
	}
}
