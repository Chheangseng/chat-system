package invite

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

// SendInvite godoc
//
//	@Summary		Invite a user to a room (owner only)
//	@Tags			invites
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			roomId	path		string					true	"Room ID (UUID)"
//	@Param			body	body		CreateInviteRequest	true	"Invitee"
//	@Success		201		{object}	httpx.Response[InviteResponse]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Failure		403		{object}	httpx.ErrorResponse
//	@Failure		404		{object}	httpx.ErrorResponse
//	@Failure		409		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/{roomId}/invites [post]
func (h *Handler) SendInvite(c *gin.Context) {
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

// ListRoomInvites godoc
//
//	@Summary		List invites of a room (owner only)
//	@Tags			invites
//	@Produce		json
//	@Security		BearerAuth
//	@Param			roomId	path		string	true	"Room ID (UUID)"
//	@Param			before	query		string	false	"Cursor (UUID)"
//	@Param			limit	query		int		false	"Page size (1-100)"
//	@Success		200		{object}	httpx.Response[httpx.CursorData[InviteResponse]]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Failure		403		{object}	httpx.ErrorResponse
//	@Router			/api/v1/rooms/{roomId}/invites [get]
func (h *Handler) ListRoomInvites(c *gin.Context) {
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

	resp, err := h.service.ListRoomInvites(c.Request.Context(), roomID, userID, beforeID, limit)
	if err != nil {
		_ = c.Error(err)
		return
	}

	var nextCursor string
	if resp.NextCursor != nil {
		nextCursor = resp.NextCursor.String()
	}
	httpx.OK(c, httpx.CursorData[InviteResponse]{
		Items:      resp.Invites,
		NextCursor: nextCursor,
		HasMore:    resp.HasMore,
	})
}

// ListMyPendingInvites godoc
//
//	@Summary		List my pending invites
//	@Tags			invites
//	@Produce		json
//	@Security		BearerAuth
//	@Param			before	query		string	false	"Cursor (UUID)"
//	@Param			limit	query		int		false	"Page size (1-100)"
//	@Success		200		{object}	httpx.Response[httpx.CursorData[InviteResponse]]
//	@Failure		400		{object}	httpx.ErrorResponse
//	@Failure		401		{object}	httpx.ErrorResponse
//	@Router			/api/v1/invites/pending [get]
func (h *Handler) ListMyPendingInvites(c *gin.Context) {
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

	resp, err := h.service.ListMyPendingInvites(c.Request.Context(), userID, beforeID, limit)
	if err != nil {
		_ = c.Error(err)
		return
	}

	var nextCursor string
	if resp.NextCursor != nil {
		nextCursor = resp.NextCursor.String()
	}
	httpx.OK(c, httpx.CursorData[InviteResponse]{
		Items:      resp.Invites,
		NextCursor: nextCursor,
		HasMore:    resp.HasMore,
	})
}

// AcceptInvite godoc
//
//	@Summary		Accept an invite (joins the room)
//	@Tags			invites
//	@Produce		json
//	@Security		BearerAuth
//	@Param			inviteId	path		string	true	"Invite ID (UUID)"
//	@Success		200			{object}	httpx.Response[InviteResponse]
//	@Failure		400			{object}	httpx.ErrorResponse
//	@Failure		401			{object}	httpx.ErrorResponse
//	@Failure		404			{object}	httpx.ErrorResponse
//	@Failure		409			{object}	httpx.ErrorResponse
//	@Router			/api/v1/invites/{inviteId}/accept [post]
func (h *Handler) AcceptInvite(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	inviteID, err := uuid.Parse(c.Param("inviteId"))
	if err != nil {
		_ = c.Error(InvalidInviteID(err))
		return
	}

	resp, err := h.service.AcceptInvite(c.Request.Context(), inviteID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

// DeclineInvite godoc
//
//	@Summary		Decline an invite
//	@Tags			invites
//	@Produce		json
//	@Security		BearerAuth
//	@Param			inviteId	path		string	true	"Invite ID (UUID)"
//	@Success		200			{object}	httpx.Response[InviteResponse]
//	@Failure		400			{object}	httpx.ErrorResponse
//	@Failure		401			{object}	httpx.ErrorResponse
//	@Failure		404			{object}	httpx.ErrorResponse
//	@Failure		409			{object}	httpx.ErrorResponse
//	@Router			/api/v1/invites/{inviteId}/decline [post]
func (h *Handler) DeclineInvite(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	inviteID, err := uuid.Parse(c.Param("inviteId"))
	if err != nil {
		_ = c.Error(InvalidInviteID(err))
		return
	}

	resp, err := h.service.DeclineInvite(c.Request.Context(), inviteID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

// RevokeInvite godoc
//
//	@Summary		Revoke an invite (inviter/owner)
//	@Tags			invites
//	@Produce		json
//	@Security		BearerAuth
//	@Param			inviteId	path		string	true	"Invite ID (UUID)"
//	@Success		200			{object}	httpx.Response[InviteResponse]
//	@Failure		400			{object}	httpx.ErrorResponse
//	@Failure		401			{object}	httpx.ErrorResponse
//	@Failure		403			{object}	httpx.ErrorResponse
//	@Failure		404			{object}	httpx.ErrorResponse
//	@Failure		409			{object}	httpx.ErrorResponse
//	@Router			/api/v1/invites/{inviteId}/revoke [post]
func (h *Handler) RevokeInvite(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	inviteID, err := uuid.Parse(c.Param("inviteId"))
	if err != nil {
		_ = c.Error(InvalidInviteID(err))
		return
	}

	resp, err := h.service.RevokeInvite(c.Request.Context(), inviteID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}
