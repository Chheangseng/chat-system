package room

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

func (h *Handler) CreateDirect(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	var req CreateDirectRoomRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}

	resp, err := h.service.CreateDirectRoom(c.Request.Context(), userID, req.TargetUserID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.Created(c, resp)
}

func (h *Handler) CreateGroup(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	var req CreateGroupRoomRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}

	resp, err := h.service.CreateGroupRoom(c.Request.Context(), userID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.Created(c, resp)
}

func (h *Handler) ListMyRooms(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	resp, err := h.service.ListMyRooms(c.Request.Context(), userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) GetRoom(c *gin.Context) {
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

	resp, err := h.service.GetRoom(c.Request.Context(), roomID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) LeaveRoom(c *gin.Context) {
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

	if err := h.service.LeaveRoom(c.Request.Context(), roomID, userID); err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, gin.H{"left": true})
}

func (h *Handler) RemoveMember(c *gin.Context) {
	actorID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(apperr.Unauthorized("UNAUTHORIZED", "unauthorized", nil))
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(apperr.BadRequest("INVALID_ROOM_ID", "invalid roomId", err))
		return
	}

	targetUserID, err := uuid.Parse(c.Param("userId"))
	if err != nil {
		_ = c.Error(apperr.BadRequest("INVALID_USER_ID", "invalid userId", err))
		return
	}

	if err := h.service.RemoveMember(c.Request.Context(), roomID, actorID, targetUserID); err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, gin.H{"removed": true})
}
