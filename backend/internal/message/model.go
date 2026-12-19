package message

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
	"github.com/google/uuid"
)

const (
	KindText   = "text"
	KindSystem = "system"
)

// UUIDList persists a slice of UUIDs as a JSONB array without extra driver dependencies.
type UUIDList []uuid.UUID

func (l UUIDList) Value() (driver.Value, error) {
	if len(l) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal(l)
}

func (l *UUIDList) Scan(src any) error {
	if src == nil {
		*l = nil
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("cannot scan %T into UUIDList", src)
	}
	if len(raw) == 0 {
		*l = nil
		return nil
	}
	return json.Unmarshal(raw, l)
}

type Message struct {
	model.BaseModel
	model.SoftDelete
	RoomID      uuid.UUID  `gorm:"type:uuid;not null" json:"room_id"`
	SenderID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"sender_id"`
	Seq         int64      `gorm:"not null;default:0" json:"seq"`
	ClientMsgID *string    `gorm:"size:64" json:"client_msg_id,omitempty"`
	Kind        string     `gorm:"size:16;not null;default:'text'" json:"kind"`
	Content     string     `gorm:"type:text;not null" json:"content"`
	ReplyToID   *uuid.UUID `gorm:"type:uuid" json:"reply_to_id,omitempty"`
	MentionIDs  UUIDList   `gorm:"type:jsonb;default:'[]'" json:"mention_ids,omitempty"`
	EditedAt    *time.Time `gorm:"type:timestamptz" json:"edited_at,omitempty"`
}

type Reaction struct {
	model.BaseModel
	MessageID uuid.UUID `gorm:"type:uuid;not null" json:"message_id"`
	RoomID    uuid.UUID `gorm:"type:uuid;not null" json:"room_id"`
	UserID    uuid.UUID `gorm:"type:uuid;not null" json:"user_id"`
	Emoji     string    `gorm:"size:32;not null" json:"emoji"`
	ClientKey *string   `gorm:"size:64" json:"client_key,omitempty"`
}

func (Reaction) TableName() string { return "message_reactions" }
