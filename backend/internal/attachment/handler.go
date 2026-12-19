package attachment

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

func (h *Handler) Presign(c *gin.Context) {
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
	var req PresignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(err)
		return
	}
	resp, err := h.service.PresignUpload(c.Request.Context(), roomID, userID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.Created(c, resp)
}

func (h *Handler) Complete(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}
	attachmentID, err := uuid.Parse(c.Param("attachmentId"))
	if err != nil {
		_ = c.Error(InvalidID(err))
		return
	}
	resp, err := h.service.CompleteUpload(c.Request.Context(), attachmentID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}

func (h *Handler) Get(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}
	attachmentID, err := uuid.Parse(c.Param("attachmentId"))
	if err != nil {
		_ = c.Error(InvalidID(err))
		return
	}
	resp, err := h.service.GetDownloadURL(c.Request.Context(), attachmentID, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, resp)
}
