package realtime

import (
	"net/http"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type Handler struct {
	hub           *Hub
	jwtManager    *auth.JWTManager
	messageSender MessageSender
}

func NewHandler(hub *Hub, jwtManager *auth.JWTManager, sender MessageSender) *Handler {
	return &Handler{
		hub:           hub,
		jwtManager:    jwtManager,
		messageSender: sender,
	}
}

func (h *Handler) ServeWS(c *gin.Context) {
	token := httpx.ExtractTokenFromRequest(c)
	if token == "" {
		_ = c.Error(apperr.Unauthorized("MISSING_TOKEN", "missing authorization token", nil))
		return
	}

	claims, err := h.jwtManager.Verify(token)
	if err != nil {
		_ = c.Error(apperr.Unauthorized("INVALID_TOKEN", "invalid or expired token", err))
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	client := NewClient(h.hub, conn, claims.UserID, h.messageSender)
	h.hub.Register(client)

	go client.WritePump()
	go client.ReadPump()
}
