package message

import (
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/google/uuid"
)

type ListMessagesQuery struct {
	httpx.CursorQuery
	Q string `form:"q" binding:"omitempty,max=100"`
}

type SendMessageRequest struct {
	Content string `json:"content" binding:"required,min=1,max=4000"`
}

type UpdateMessageRequest struct {
	Content string `json:"content" binding:"required,min=1,max=4000"`
}

type MessageResponse struct {
	ID         uuid.UUID `json:"id"`
	RoomID     uuid.UUID `json:"room_id"`
	SenderID   uuid.UUID `json:"sender_id"`
	SenderName string    `json:"sender_name,omitempty"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type ListMessagesResponse struct {
	Messages   []MessageResponse `json:"messages"`
	NextCursor *uuid.UUID        `json:"next_cursor,omitempty"`
	HasMore    bool              `json:"has_more"`
}

func toMessageResponse(m *Message) MessageResponse {
	return MessageResponse{
		ID:        m.ID,
		RoomID:    m.RoomID,
		SenderID:  m.SenderID,
		Content:   m.Content,
		CreatedAt: m.CreatedAt.UTC(),
		UpdatedAt: m.UpdatedAt.UTC(),
	}
}
