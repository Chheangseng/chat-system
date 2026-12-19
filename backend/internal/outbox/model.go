package outbox

import (
	"time"

	"github.com/google/uuid"
)

const (
	StatusPending    = "pending"
	StatusProcessing = "processing"
	StatusSent       = "sent"
	StatusFailed     = "failed"
)

type Event struct {
	ID            int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	EventType     string     `gorm:"size:64;not null" json:"event_type"`
	AggregateType string     `gorm:"size:32;not null" json:"aggregate_type"`
	AggregateID   uuid.UUID  `gorm:"type:uuid;not null" json:"aggregate_id"`
	RoomID        *uuid.UUID `gorm:"type:uuid" json:"room_id,omitempty"`
	ActorID       *uuid.UUID `gorm:"type:uuid" json:"actor_id,omitempty"`
	Payload       []byte     `gorm:"type:jsonb;not null" json:"payload"`
	Status        string     `gorm:"size:16;not null;default:'pending'" json:"status"`
	Attempts      int        `gorm:"not null;default:0" json:"attempts"`
	NextAttemptAt time.Time  `gorm:"type:timestamptz;not null;default:now()" json:"next_attempt_at"`
	LastError     *string    `gorm:"type:text" json:"last_error,omitempty"`
	CreatedAt     time.Time  `gorm:"type:timestamptz;not null;default:now()" json:"created_at"`
	ProcessedAt   *time.Time `gorm:"type:timestamptz" json:"processed_at,omitempty"`
}

func (Event) TableName() string { return "outbox_events" }

type AuditLog struct {
	ID        int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	EventType string     `gorm:"size:64;not null" json:"event_type"`
	RoomID    *uuid.UUID `gorm:"type:uuid;index" json:"room_id,omitempty"`
	ActorID   *uuid.UUID `gorm:"type:uuid;index" json:"actor_id,omitempty"`
	TargetID  *uuid.UUID `gorm:"type:uuid" json:"target_id,omitempty"`
	Payload   []byte     `gorm:"type:jsonb;not null" json:"payload"`
	CreatedAt time.Time  `gorm:"type:timestamptz;not null;default:now()" json:"created_at"`
}

func (AuditLog) TableName() string { return "audit_logs" }

type RoomWebhook struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:uuidv7()" json:"id"`
	RoomID    uuid.UUID `gorm:"type:uuid;not null;index" json:"room_id"`
	URL       string    `gorm:"size:512;not null" json:"url"`
	Secret    string    `gorm:"size:128;not null" json:"-"`
	Enabled   bool      `gorm:"not null;default:true" json:"enabled"`
	CreatedAt time.Time `gorm:"type:timestamptz;not null" json:"created_at"`
	UpdatedAt time.Time `gorm:"type:timestamptz;not null" json:"updated_at"`
}

func (RoomWebhook) TableName() string { return "room_webhooks" }
