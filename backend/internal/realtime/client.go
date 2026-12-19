package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
	"github.com/Chheangseng/chat-system/backend/internal/platform/redisx"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 32 * 1024
	typingTTL      = 5 * time.Second
	sendBufSize    = 128
)

type MessageSender interface {
	SendFromWS(ctx context.Context, senderID uuid.UUID, payload SendMessagePayload) error
}

type RoomAccessChecker interface {
	IsActiveMember(ctx context.Context, roomID, userID uuid.UUID) (bool, error)
	ListActiveRoomIDsByUser(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
}

type ReceiptUpdater interface {
	UpdateDeliveredFromWS(ctx context.Context, roomID, userID uuid.UUID, seq int64) error
	UpdateReadFromWS(ctx context.Context, roomID, userID uuid.UUID, seq int64) error
}

type SyncProvider interface {
	SyncSinceSeq(ctx context.Context, roomID, userID uuid.UUID, lastSeenSeq int64, limit int) (any, error)
}

type ClientDeps struct {
	Sender      MessageSender
	Rooms       RoomAccessChecker
	Receipts    ReceiptUpdater
	Sync        SyncProvider
	Presence    *redisx.PresenceStore
	RateLimiter *redisx.RateLimiter
}

type Client struct {
	hub       *Hub
	conn      *websocket.Conn
	userID    uuid.UUID
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
	rooms     map[uuid.UUID]struct{}
	deps      ClientDeps
}

func NewClient(hub *Hub, conn *websocket.Conn, userID uuid.UUID, deps ClientDeps) *Client {
	return &Client{
		hub:    hub,
		conn:   conn,
		userID: userID,
		send:   make(chan []byte, sendBufSize),
		done:   make(chan struct{}),
		rooms:  make(map[uuid.UUID]struct{}),
		deps:   deps,
	}
}

func (c *Client) closeSignal() {
	c.closeOnce.Do(func() {
		close(c.done)
	})
}

func (c *Client) trySend(data []byte) bool {
	select {
	case <-c.done:
		return true
	default:
	}
	select {
	case c.send <- data:
		return true
	case <-c.done:
		return true
	default:
		return false
	}
}

func (c *Client) ReadPump() {
	defer func() {
		c.hub.Unregister(c)
		if c.deps.Presence != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			if becameOffline, err := c.deps.Presence.Disconnect(ctx, c.userID); err == nil && becameOffline {
				c.broadcastPresence(false)
			}
			cancel()
		}
		_ = c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().UTC().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		if c.deps.Presence != nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = c.deps.Presence.Heartbeat(ctx, c.userID)
			}()
		}
		return c.conn.SetReadDeadline(time.Now().UTC().Add(pongWait))
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		// Copy buffer ownership isn't needed since gorilla allocates per ReadMessage; dispatch to bounded pool.
		payload := raw
		if !c.hub.Submit(func() { c.handleInbound(payload) }) {
			c.sendErrorCode("RATE_LIMITED", "server busy, please retry", "")
		}
	}
}

func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case <-c.done:
			_ = c.conn.SetWriteDeadline(time.Now().UTC().Add(writeWait))
			_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
			return

		case msg := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().UTC().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().UTC().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Client) handleInbound(raw []byte) {
	var env InboundEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		c.sendErrorCode("INVALID_JSON", "invalid event JSON", "")
		return
	}

	switch env.Type {
	case EventMessageSend:
		var payload SendMessagePayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			c.sendErrorCode("INVALID_PAYLOAD", "invalid message.send payload", "")
			return
		}
		if c.deps.RateLimiter != nil {
			rlCtx, rlCancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			res, err := c.deps.RateLimiter.Allow(rlCtx, "ws:msg:"+c.userID.String(), 30, 5*time.Second)
			rlCancel()
			if err == nil && !res.Allowed {
				c.sendErrorCode("RATE_LIMITED", "sending messages too fast", payload.ClientMsgID)
				return
			}
		}
		if c.deps.Sender == nil {
			c.sendErrorCode("UNAVAILABLE", "messaging unavailable", payload.ClientMsgID)
			return
		}
		ctx, cancel := context.WithTimeout(model.WithActorID(context.Background(), c.userID), 5*time.Second)
		defer cancel()
		if err := c.deps.Sender.SendFromWS(ctx, c.userID, payload); err != nil {
			c.sendAppError(err, "failed to send message", payload.ClientMsgID)
		}

	case EventTypingStart, EventTypingStop:
		var payload TypingPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil || payload.RoomID == uuid.Nil {
			c.sendErrorCode("INVALID_PAYLOAD", "invalid typing payload", "")
			return
		}
		if c.deps.Rooms != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			ok, err := c.deps.Rooms.IsActiveMember(ctx, payload.RoomID, c.userID)
			cancel()
			if err != nil || !ok {
				return
			}
		}
		c.hub.SendToRoom(payload.RoomID, NewEvent(EventTypingUpdated, TypingEventPayload{
			RoomID:    payload.RoomID,
			UserID:    c.userID,
			Typing:    env.Type == EventTypingStart,
			ExpiresAt: time.Now().UTC().Add(typingTTL),
		}))

	case EventPresencePing:
		if c.deps.Presence != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = c.deps.Presence.Heartbeat(ctx, c.userID)
			cancel()
		}

	case EventRoomSubscribe:
		var payload RoomRefPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil || payload.RoomID == uuid.Nil {
			c.sendErrorCode("INVALID_PAYLOAD", "invalid room.subscribe payload", "")
			return
		}
		if c.deps.Rooms != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			ok, err := c.deps.Rooms.IsActiveMember(ctx, payload.RoomID, c.userID)
			cancel()
			if err != nil || !ok {
				c.sendErrorCode("ROOM_NOT_MEMBER", "not a member of this room", "")
				return
			}
		}
		c.hub.SubscribeClientToRoom(c, payload.RoomID)

	case EventRoomUnsubscribe:
		var payload RoomRefPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil || payload.RoomID == uuid.Nil {
			return
		}
		c.hub.UnsubscribeClientFromRoom(c, payload.RoomID)

	case EventReceiptDelivered:
		var payload ReceiptPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil || payload.RoomID == uuid.Nil || payload.Seq <= 0 {
			c.sendErrorCode("INVALID_PAYLOAD", "invalid receipt.delivered payload", "")
			return
		}
		if c.deps.Receipts == nil {
			return
		}
		ctx, cancel := context.WithTimeout(model.WithActorID(context.Background(), c.userID), 3*time.Second)
		defer cancel()
		if err := c.deps.Receipts.UpdateDeliveredFromWS(ctx, payload.RoomID, c.userID, payload.Seq); err != nil {
			c.sendAppError(err, "failed to update delivery receipt", "")
		}

	case EventReceiptRead:
		var payload ReceiptPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil || payload.RoomID == uuid.Nil || payload.Seq <= 0 {
			c.sendErrorCode("INVALID_PAYLOAD", "invalid receipt.read payload", "")
			return
		}
		if c.deps.Receipts == nil {
			return
		}
		ctx, cancel := context.WithTimeout(model.WithActorID(context.Background(), c.userID), 3*time.Second)
		defer cancel()
		if err := c.deps.Receipts.UpdateReadFromWS(ctx, payload.RoomID, c.userID, payload.Seq); err != nil {
			c.sendAppError(err, "failed to update read receipt", "")
		}

	case EventSyncRequest:
		var payload SyncRequestPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil || payload.RoomID == uuid.Nil {
			c.sendErrorCode("INVALID_PAYLOAD", "invalid sync.request payload", "")
			return
		}
		if c.deps.Sync == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		resp, err := c.deps.Sync.SyncSinceSeq(ctx, payload.RoomID, c.userID, payload.LastSeenSeq, 100)
		if err != nil {
			c.sendAppError(err, "failed to sync messages", "")
			return
		}
		c.sendEvent(NewEvent(EventSyncResponse, resp))

	default:
		c.sendErrorCode("UNSUPPORTED_EVENT", "unsupported event type: "+env.Type, "")
	}
}

func (c *Client) broadcastPresence(online bool) {
	c.hub.mu.RLock()
	roomIDs := make([]uuid.UUID, 0, len(c.rooms))
	for rid := range c.rooms {
		roomIDs = append(roomIDs, rid)
	}
	c.hub.mu.RUnlock()

	evt := NewEvent(EventPresenceUpdated, PresenceEventPayload{
		UserID:    c.userID,
		Online:    online,
		Timestamp: time.Now().UTC(),
	})
	for _, rid := range roomIDs {
		c.hub.SendToRoom(rid, evt)
	}
}

func (c *Client) sendEvent(event Event) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	c.trySend(data)
}

func (c *Client) sendAppError(err error, fallback, clientMsgID string) {
	var appErr *apperr.AppError
	if errors.As(err, &appErr) && appErr.HTTPStatus < http.StatusInternalServerError {
		c.sendErrorCode(appErr.Code, appErr.Message, clientMsgID)
		return
	}
	log.Printf("realtime: error for user %s: %v", c.userID, err)
	c.sendErrorCode("INTERNAL_ERROR", fallback, clientMsgID)
}

func (c *Client) sendErrorCode(code, msg, clientMsgID string) {
	c.sendEvent(NewEvent(EventError, ErrorPayload{
		Code:        code,
		Message:     msg,
		ClientMsgID: clientMsgID,
	}))
}
