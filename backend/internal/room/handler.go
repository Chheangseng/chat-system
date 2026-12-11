package room

import (
	"errors"
	"net/http"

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

func (h *Handler) CreateDirect(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateDirectRoomRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.service.CreateDirectRoom(c.Request.Context(), userID, req.TargetUserID)
	if err != nil {
		mapRoomError(c, err)
		return
	}
	httpx.JSON(c, http.StatusCreated, resp)
}

func (h *Handler) CreateGroup(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateGroupRoomRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.service.CreateGroupRoom(c.Request.Context(), userID, req)
	if err != nil {
		mapRoomError(c, err)
		return
	}
	httpx.JSON(c, http.StatusCreated, resp)
}

func (h *Handler) ListMyRooms(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	resp, err := h.service.ListMyRooms(c.Request.Context(), userID)
	if err != nil {
		httpx.Error(c, http.StatusInternalServerError, "failed to list rooms")
		return
	}
	httpx.JSON(c, http.StatusOK, resp)
}

func (h *Handler) GetRoom(c *gin.Context) {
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

	resp, err := h.service.GetRoom(c.Request.Context(), roomID, userID)
	if err != nil {
		mapRoomError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, resp)
}

func (h *Handler) LeaveRoom(c *gin.Context) {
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

	if err := h.service.LeaveRoom(c.Request.Context(), roomID, userID); err != nil {
		mapRoomError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, gin.H{"left": true})
}

func (h *Handler) RemoveMember(c *gin.Context) {
	actorID, ok := httpx.CurrentUserID(c)
	if !ok {
		httpx.Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid roomId")
		return
	}

	targetUserID, err := uuid.Parse(c.Param("userId"))
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "invalid userId")
		return
	}

	if err := h.service.RemoveMember(c.Request.Context(), roomID, actorID, targetUserID); err != nil {
		mapRoomError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, gin.H{"removed": true})
}

func mapRoomError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrCannotChatWithSelf),
		errors.Is(err, ErrOwnerCannotLeave),
		errors.Is(err, ErrCannotRemoveOwner),
		errors.Is(err, ErrCannotRemoveInDirect):
		httpx.Error(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrNotRoomMember),
		errors.Is(err, ErrNotRoomOwner):
		httpx.Error(c, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrRoomNotFound),
		errors.Is(err, ErrTargetUserNotFound),
		errors.Is(err, ErrTargetNotRoomMember):
		httpx.Error(c, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrDirectRoomExists):
		httpx.Error(c, http.StatusConflict, err.Error())
	default:
		httpx.Error(c, http.StatusInternalServerError, "room operation failed")
	}
}
