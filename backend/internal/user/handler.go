package user

import (
	"strings"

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

func (h *Handler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}

	resp, err := h.service.Register(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	httpx.Created(c, resp)
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}

	resp, err := h.service.Login(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	httpx.OK(c, resp)
}

func (h *Handler) Refresh(c *gin.Context) {
	var req RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}

	resp, err := h.service.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		_ = c.Error(err)
		return
	}

	httpx.OK(c, resp)
}

func (h *Handler) Me(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	resp, err := h.service.GetByID(c.Request.Context(), userID)
	if err != nil {
		_ = c.Error(err)
		return
	}

	httpx.OK(c, resp)
}

func (h *Handler) UpdateMe(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	var req UpdateMeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}

	resp, err := h.service.UpdateMe(c.Request.Context(), userID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	httpx.OK(c, resp)
}

func (h *Handler) ListUsers(c *gin.Context) {
	if _, ok := httpx.CurrentUserID(c); !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	var query ListUsersQuery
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

	resp, err := h.service.ListUsers(c.Request.Context(), query.Q, beforeID, limit)
	if err != nil {
		_ = c.Error(err)
		return
	}

	var nextCursor string
	if resp.NextCursor != nil {
		nextCursor = resp.NextCursor.String()
	}
	httpx.OK(c, httpx.CursorData[PublicUserResponse]{
		Items:      resp.Users,
		NextCursor: nextCursor,
		HasMore:    resp.HasMore,
	})
}

func (h *Handler) GetPresence(c *gin.Context) {
	if _, ok := httpx.CurrentUserID(c); !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}

	raw := strings.TrimSpace(c.Query("ids"))
	if raw == "" {
		httpx.OK(c, gin.H{"online": map[string]bool{}})
		return
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 100 {
		parts = parts[:100]
	}
	ids := make([]uuid.UUID, 0, len(parts))
	for _, p := range parts {
		if id, err := uuid.Parse(strings.TrimSpace(p)); err == nil {
			ids = append(ids, id)
		}
	}

	online, err := h.service.GetPresence(c.Request.Context(), ids)
	if err != nil {
		_ = c.Error(err)
		return
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id.String()] = online[id]
	}
	httpx.OK(c, gin.H{"online": out})
}
