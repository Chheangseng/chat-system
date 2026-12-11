package message

import (
	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
	"github.com/google/uuid"
)

type Message struct {
	model.BaseModel
	RoomID   uuid.UUID `gorm:"type:uuid;not null;index:idx_messages_room_id_id,priority:1" json:"room_id"`
	SenderID uuid.UUID `gorm:"type:uuid;not null;index" json:"sender_id"`
	Content  string    `gorm:"type:text;not null" json:"content"`
}
