package message

import (
	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
	"github.com/google/uuid"
)

type Message struct {
	model.BaseModel
	RoomID   uuid.UUID `gorm:"type:uuid;not null" json:"room_id"`
	SenderID uuid.UUID `gorm:"type:uuid;not null;index" json:"sender_id"`
	Content  string    `gorm:"type:text;not null" json:"content"`
}
