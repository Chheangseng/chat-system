package realtime

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	// Inbound client events
	EventMessageSend = "message.send"

	// Outbound server events
	EventMessageCreated = "message.created"
	EventMessageUpdated = "message.updated"
	EventMessageDeleted = "message.deleted"
	EventInviteReceived = "invite.received"
	EventInviteAccepted = "invite.accepted"
	EventMemberLeft     = "member.left"
	EventMemberRemoved  = "member.removed"
	EventError          = "error"
)

type Event struct {
	Type      string    `json:"type"`
	Payload   any       `json:"payload"`
	Timestamp time.Time `json:"timestamp"`
}

func NewEvent(eventType string, payload any) Event {
	return Event{
		Type:      eventType,
		Payload:   payload,
		Timestamp: time.Now().UTC(),
	}
}

type InboundEnvelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type SendMessagePayload struct {
	RoomID  uuid.UUID `json:"room_id"`
	Content string    `json:"content"`
}

type ErrorPayload struct {
	Message string `json:"message"`
}

// Notifier abstracts real-time event fan-out so domain services remain decoupled from WebSocket internals.
type Notifier interface {
	SendToUser(userID uuid.UUID, event Event)
	SendToUsers(userIDs []uuid.UUID, event Event)
}
