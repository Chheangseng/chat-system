package room

import (
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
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
		_ = c.Error(auth.Unauthorized())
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
		_ = c.Error(auth.Unauthorized())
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
		_ = c.Error(auth.Unauthorized())
		return
	}

	var query httpx.CursorQuery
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

	resp, err := h.service.ListMyRooms(c.Request.Context(), userID, beforeID, limit)
	if err != nil {
		_ = c.Error(err)
		return
	}

	var nextCursor string
	if resp.NextCursor != nil {
		nextCursor = resp.NextCursor.String()
	}
	httpx.OK(c, httpx.CursorData[RoomResponse]{
		Items:      resp.Rooms,
		NextCursor: nextCursor,
		HasMore:    resp.HasMore,
	})
}

func (h *Handler) GetRoom(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(InvalidRoomID(err))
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
		_ = c.Error(auth.Unauthorized())
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(InvalidRoomID(err))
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
		_ = c.Error(auth.Unauthorized())
		return
	}

	roomID, err := uuid.Parse(c.Param("roomId"))
	if err != nil {
		_ = c.Error(InvalidRoomID(err))
		return
	}

	targetUserID, err := uuid.Parse(c.Param("userId"))
	if err != nil {
		_ = c.Error(InvalidUserID(err))
		return
	}

	if err := h.service.RemoveMember(c.Request.Context(), roomID, actorID, targetUserID); err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, gin.H{"removed": true})
}
