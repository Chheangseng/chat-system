package realtime

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	// Inbound client events
	EventMessageSend      = "message.send"
	EventTypingStart      = "typing.start"
	EventTypingStop       = "typing.stop"
	EventPresencePing     = "presence.ping"
	EventRoomSubscribe    = "room.subscribe"
	EventRoomUnsubscribe  = "room.unsubscribe"
	EventReceiptDelivered = "receipt.delivered"
	EventReceiptRead      = "receipt.read"
	EventSyncRequest      = "sync.request"

	// Outbound server events
	EventMessageCreated    = "message.created"
	EventMessageUpdated    = "message.updated"
	EventMessageDeleted    = "message.deleted"
	EventMessageAcked      = "message.acked"
	EventReactionUpdated   = "reaction.updated"
	EventInviteReceived    = "invite.received"
	EventInviteAccepted    = "invite.accepted"
	EventMemberJoined      = "member.joined"
	EventMemberLeft        = "member.left"
	EventMemberRemoved     = "member.removed"
	EventMemberRoleUpdated = "member.role_updated"
	EventMemberMuted       = "member.muted"
	EventMemberBanned      = "member.banned"
	EventMemberUnbanned    = "member.unbanned"
	EventRoomUpdated       = "room.updated"
	EventRoomStatusChanged = "room.status_changed"
	EventTypingUpdated     = "typing.updated"
	EventPresenceUpdated   = "presence.updated"
	EventReceiptUpdated    = "receipt.updated"
	EventSyncResponse      = "sync.response"
	EventError             = "error"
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
	RoomID        uuid.UUID   `json:"room_id"`
	Content       string      `json:"content"`
	ClientMsgID   string      `json:"client_msg_id,omitempty"`
	ReplyToID     *uuid.UUID  `json:"reply_to_id,omitempty"`
	MentionIDs    []uuid.UUID `json:"mention_ids,omitempty"`
	AttachmentIDs []uuid.UUID `json:"attachment_ids,omitempty"`
}

type TypingPayload struct {
	RoomID uuid.UUID `json:"room_id"`
}

type RoomRefPayload struct {
	RoomID uuid.UUID `json:"room_id"`
}

type ReceiptPayload struct {
	RoomID uuid.UUID `json:"room_id"`
	Seq    int64     `json:"seq"`
}

type SyncRequestPayload struct {
	RoomID      uuid.UUID `json:"room_id"`
	LastSeenSeq int64     `json:"last_seen_seq"`
}

type ErrorPayload struct {
	Code        string `json:"code,omitempty"`
	Message     string `json:"message"`
	ClientMsgID string `json:"client_msg_id,omitempty"`
}

type TypingEventPayload struct {
	RoomID    uuid.UUID `json:"room_id"`
	UserID    uuid.UUID `json:"user_id"`
	Typing    bool      `json:"typing"`
	ExpiresAt time.Time `json:"expires_at"`
}

type PresenceEventPayload struct {
	UserID    uuid.UUID `json:"user_id"`
	Online    bool      `json:"online"`
	Timestamp time.Time `json:"timestamp"`
}

// Notifier abstracts real-time event fan-out so domain services remain decoupled from WebSocket internals.
type Notifier interface {
	SendToUser(userID uuid.UUID, event Event)
	SendToUsers(userIDs []uuid.UUID, event Event)
	SendToRoom(roomID uuid.UUID, event Event)
	SubscribeUserToRoom(userID, roomID uuid.UUID)
	UnsubscribeUserFromRoom(userID, roomID uuid.UUID)
}
