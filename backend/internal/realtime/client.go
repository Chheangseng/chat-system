package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 16 * 1024
)

type MessageSender interface {
	SendFromWS(ctx context.Context, roomID, senderID uuid.UUID, content string) error
}

type Client struct {
	hub           *Hub
	conn          *websocket.Conn
	userID        uuid.UUID
	send          chan []byte
	messageSender MessageSender
}

func NewClient(hub *Hub, conn *websocket.Conn, userID uuid.UUID, sender MessageSender) *Client {
	return &Client{
		hub:           hub,
		conn:          conn,
		userID:        userID,
		send:          make(chan []byte, 64),
		messageSender: sender,
	}
}

func (c *Client) ReadPump() {
	defer func() {
		c.hub.Unregister(c)
		_ = c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().UTC().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().UTC().Add(pongWait))
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		c.handleInbound(raw)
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
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().UTC().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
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
		c.sendError("invalid event JSON")
		return
	}

	switch env.Type {
	case EventMessageSend:
		var payload SendMessagePayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			c.sendError("invalid message.send payload")
			return
		}
		if c.messageSender == nil {
			c.sendError("messaging unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(model.WithActorID(context.Background(), c.userID), 5*time.Second)
		defer cancel()
		if err := c.messageSender.SendFromWS(ctx, payload.RoomID, c.userID, payload.Content); err != nil {
			var appErr *apperr.AppError
			if errors.As(err, &appErr) && appErr.HTTPStatus < http.StatusInternalServerError {
				c.sendError(appErr.Message)
				return
			}
			log.Printf("realtime: message.send failed for user %s: %v", c.userID, err)
			c.sendError("failed to send message")
		}

	default:
		c.sendError("unsupported event type: " + env.Type)
	}
}

func (c *Client) sendError(msg string) {
	data, err := json.Marshal(NewEvent(EventError, ErrorPayload{Message: msg}))
	if err != nil {
		return
	}
	select {
	case c.send <- data:
	default:
	}
}
