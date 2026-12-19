package msgdto

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// UUIDList persists/scans a JSONB array of UUIDs without extra driver dependencies.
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

// MessageResponse is the shared message DTO used by both message and room packages.
type MessageResponse struct {
	ID          uuid.UUID   `json:"id"`
	RoomID      uuid.UUID   `json:"room_id"`
	SenderID    uuid.UUID   `json:"sender_id"`
	Seq         int64       `json:"seq"`
	ClientMsgID *string     `json:"client_msg_id,omitempty"`
	Kind        string      `json:"kind"`
	Content     string      `json:"content"`
	ReplyToID   *uuid.UUID  `json:"reply_to_id,omitempty"`
	MentionIDs  UUIDList    `json:"mention_ids,omitempty" gorm:"type:jsonb"`
	EditedAt    *time.Time  `json:"edited_at,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}
