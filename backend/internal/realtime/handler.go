package realtime

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/Chheangseng/chat-system/backend/internal/platform/redisx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Handler struct {
	hub            *Hub
	tickets        *redisx.TicketStore
	deps           ClientDeps
	allowedOrigins []string
	upgrader       websocket.Upgrader
}

func NewHandler(hub *Hub, tickets *redisx.TicketStore, deps ClientDeps, allowedOrigins []string) *Handler {
	h := &Handler{
		hub:            hub,
		tickets:        tickets,
		deps:           deps,
		allowedOrigins: allowedOrigins,
	}
	h.upgrader = websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin: func(r *http.Request) bool {
			return httpx.IsOriginAllowed(r.Header.Get("Origin"), h.allowedOrigins, true)
		},
	}
	return h
}

// IssueTicket godoc
//
//	@Summary		Issue a single-use short-lived WebSocket handshake ticket
//	@Tags			auth
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	httpx.Response[map[string]any]
//	@Failure		401	{object}	httpx.ErrorResponse
//	@Router			/api/v1/auth/ws-ticket [post]
func (h *Handler) IssueTicket(c *gin.Context) {
	userID, ok := httpx.CurrentUserID(c)
	if !ok {
		_ = c.Error(auth.Unauthorized())
		return
	}
	if h.tickets == nil {
		_ = c.Error(auth.Unauthorized())
		return
	}
	ticket, err := h.tickets.Issue(c.Request.Context(), userID, httpx.CurrentUsername(c))
	if err != nil {
		_ = c.Error(err)
		return
	}
	httpx.OK(c, gin.H{
		"ticket":     ticket,
		"expires_in": int(h.tickets.TTL().Seconds()),
	})
}

func (h *Handler) ServeWS(c *gin.Context) {
	ticket := strings.TrimSpace(c.Query("ticket"))
	if ticket == "" {
		_ = c.Error(auth.MissingToken())
		return
	}
	if h.tickets == nil {
		_ = c.Error(auth.InvalidToken(redisx.ErrInvalidTicket))
		return
	}

	claims, err := h.tickets.Consume(c.Request.Context(), ticket)
	if err != nil {
		_ = c.Error(auth.InvalidToken(err))
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	var initialRooms []uuid.UUID
	if h.deps.Rooms != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if ids, err := h.deps.Rooms.ListActiveRoomIDsByUser(ctx, claims.UserID); err == nil {
			initialRooms = ids
		}
		cancel()
	}

	client := NewClient(h.hub, conn, claims.UserID, h.deps)
	h.hub.Register(client, initialRooms)

	if h.deps.Presence != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if becameOnline, err := h.deps.Presence.Connect(ctx, claims.UserID); err == nil && becameOnline {
			client.broadcastPresence(true)
		}
		cancel()
	}

	go client.WritePump()
	go client.ReadPump()
}
