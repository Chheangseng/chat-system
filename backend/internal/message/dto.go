package message

import (
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/attachment"
	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/google/uuid"
)

type ListMessagesQuery struct {
	httpx.CursorQuery
	BeforeSeq int64  `form:"before_seq" binding:"omitempty,min=1"`
	AfterSeq  int64  `form:"after_seq" binding:"omitempty,min=0"`
	Q         string `form:"q" binding:"omitempty,max=100"`
}

type SyncMessagesQuery struct {
	LastSeenSeq int64 `form:"last_seen_seq" binding:"omitempty,min=0"`
	Limit       int   `form:"limit" binding:"omitempty,min=1,max=200"`
}

type SendMessageRequest struct {
	Content       string      `json:"content" binding:"max=4000"`
	ClientMsgID   string      `json:"client_msg_id" binding:"omitempty,max=64"`
	ReplyToID     *uuid.UUID  `json:"reply_to_id"`
	MentionIDs    []uuid.UUID `json:"mention_ids" binding:"omitempty,max=50"`
	AttachmentIDs []uuid.UUID `json:"attachment_ids" binding:"omitempty,max=10"`
}

type UpdateMessageRequest struct {
	Content string `json:"content" binding:"required,min=1,max=4000"`
}

type ReactionRequest struct {
	Emoji     string `json:"emoji" binding:"required,min=1,max=32"`
	ClientKey string `json:"client_key" binding:"omitempty,max=64"`
}

type ReactionSummary struct {
	Emoji   string      `json:"emoji"`
	Count   int         `json:"count"`
	UserIDs []uuid.UUID `json:"user_ids"`
}

type MessageResponse struct {
	ID          uuid.UUID                       `json:"id"`
	RoomID      uuid.UUID                       `json:"room_id"`
	SenderID    uuid.UUID                       `json:"sender_id"`
	SenderName  string                          `json:"sender_name,omitempty"`
	Seq         int64                           `json:"seq"`
	ClientMsgID *string                         `json:"client_msg_id,omitempty"`
	Kind        string                          `json:"kind"`
	Content     string                          `json:"content"`
	ReplyToID   *uuid.UUID                      `json:"reply_to_id,omitempty"`
	MentionIDs  []uuid.UUID                     `json:"mention_ids,omitempty"`
	Attachments []attachment.AttachmentResponse `json:"attachments,omitempty"`
	Reactions   []ReactionSummary               `json:"reactions,omitempty"`
	EditedAt    *time.Time                      `json:"edited_at,omitempty"`
	CreatedAt   time.Time                       `json:"created_at"`
	UpdatedAt   time.Time                       `json:"updated_at"`
}

type ListMessagesResponse struct {
	Messages      []MessageResponse `json:"messages"`
	NextCursor    *uuid.UUID        `json:"next_cursor,omitempty"`
	NextBeforeSeq *int64            `json:"next_before_seq,omitempty"`
	HasMore       bool              `json:"has_more"`
}

type SyncMessagesResponse struct {
	RoomID    uuid.UUID         `json:"room_id"`
	Messages  []MessageResponse `json:"messages"`
	LatestSeq int64             `json:"latest_seq"`
	HasMore   bool              `json:"has_more"`
}

func toMessageResponse(m *Message) MessageResponse {
	var editedAt *time.Time
	if m.EditedAt != nil {
		t := m.EditedAt.UTC()
		editedAt = &t
	}
	kind := m.Kind
	if kind == "" {
		kind = KindText
	}
	var mentions []uuid.UUID
	if len(m.MentionIDs) > 0 {
		mentions = []uuid.UUID(m.MentionIDs)
	}
	return MessageResponse{
		ID:          m.ID,
		RoomID:      m.RoomID,
		SenderID:    m.SenderID,
		Seq:         m.Seq,
		ClientMsgID: m.ClientMsgID,
		Kind:        kind,
		Content:     m.Content,
		ReplyToID:   m.ReplyToID,
		MentionIDs:  mentions,
		EditedAt:    editedAt,
		CreatedAt:   m.CreatedAt.UTC(),
		UpdatedAt:   m.UpdatedAt.UTC(),
	}
}
