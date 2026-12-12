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

// CreateDirect godoc
//
//	@Summary		Create (or get) a direct 1-on-1 room
//	@Tags			rooms
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		CreateDirectRoomRequest	true	"Target user"
//	@Success		201		{object}	httpx.Response[RoomResponse]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Failure		404		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/direct [post]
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

// CreateGroup godoc
//
//	@Summary		Create a group room
//	@Tags			rooms
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		CreateGroupRoomRequest	true	"Group details"
//	@Success		201		{object}	httpx.Response[RoomResponse]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/group [post]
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

// ListMyRooms godoc
//
//	@Summary		List rooms of the current user
//	@Tags			rooms
//	@Produce		json
//	@Security		BearerAuth
//	@Param			before	query		string	false	"Cursor (UUID)"
//	@Param			limit	query		int		false	"Page size (1-100)"
//	@Param			q		query		string	false	"Filter by room name or direct-chat participant (case-insensitive substring)"
//	@Param			type	query		string	false	"Filter by room type (all, direct, group)"	Enums(all, direct, group)	default(all)
//	@Success		200		{object}	httpx.Response[httpx.CursorData[RoomResponse]]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms [get]
func (h *Handler) ListMyRooms(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	var query ListRoomsQuery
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

	resp, err := h.service.ListMyRooms(c.Request.Context(), userID, query.Q, query.Type, beforeID, limit)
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

// GetRoom godoc
//
//	@Summary		Get a room
//	@Tags			rooms
//	@Produce		json
//	@Security		BearerAuth
//	@Param			roomId	path		string	true	"Room ID (UUID)"
//	@Success		200		{object}	httpx.Response[RoomResponse]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Failure		403		{object}	httpx.ErrorResponse
//	@Failure		404		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/{roomId} [get]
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

// LeaveRoom godoc
//
//	@Summary		Leave a room
//	@Tags			rooms
//	@Produce		json
//	@Security		BearerAuth
//	@Param			roomId	path		string	true	"Room ID (UUID)"
//	@Success		200		{object}	httpx.Response[map[string]bool]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Failure		404		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/{roomId}/leave [post]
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

// RemoveMember godoc
//
//	@Summary		Remove a member from a room (owner only)
//	@Tags			rooms
//	@Produce		json
//	@Security		BearerAuth
//	@Param			roomId	path		string	true	"Room ID (UUID)"
//	@Param			userId	path		string	true	"User ID (UUID)"
//	@Success		200		{object}	httpx.Response[map[string]bool]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Failure		403		{object}	httpx.ErrorResponse
//	@Failure		404		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/{roomId}/members/{userId} [delete]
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
