package attachment

import (
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
	"github.com/google/uuid"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusReady    Status = "ready"
	StatusAttached Status = "attached"
	StatusRejected Status = "rejected"
)

const (
	MaxFileSizeBytes int64 = 25 * 1024 * 1024 // 25 MB
	PresignPutTTL          = 10 * time.Minute
	PresignGetTTL          = 15 * time.Minute
)

var AllowedContentTypes = map[string]bool{
	"image/jpeg":       true,
	"image/png":        true,
	"image/gif":        true,
	"image/webp":       true,
	"application/pdf":  true,
	"text/plain":       true,
	"text/csv":         true,
	"text/markdown":    true,
	"video/mp4":        true,
	"video/webm":       true,
	"audio/mpeg":       true,
	"audio/mp4":        true,
	"audio/ogg":        true,
	"audio/wav":        true,
	"audio/webm":       true,
}

type Attachment struct {
	model.BaseModel
	RoomID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"room_id"`
	UploaderID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"uploader_id"`
	MessageID   *uuid.UUID `gorm:"type:uuid" json:"message_id,omitempty"`
	ObjectKey   string     `gorm:"size:255;not null" json:"object_key"`
	Filename    string     `gorm:"size:255;not null" json:"filename"`
	ContentType string     `gorm:"size:128;not null" json:"content_type"`
	SizeBytes   int64      `gorm:"not null" json:"size_bytes"`
	Status      Status     `gorm:"size:16;not null;default:'pending'" json:"status"`
	ETag        *string    `gorm:"size:128" json:"etag,omitempty"`
	CompletedAt *time.Time `gorm:"type:timestamptz" json:"completed_at,omitempty"`
}

func (Attachment) TableName() string { return "attachments" }
