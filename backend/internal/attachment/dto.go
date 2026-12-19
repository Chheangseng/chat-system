package attachment

import (
	"time"

	"github.com/google/uuid"
)

type PresignRequest struct {
	Filename    string `json:"filename" binding:"required,min=1,max=255"`
	ContentType string `json:"content_type" binding:"required,min=3,max=128"`
	SizeBytes   int64  `json:"size_bytes" binding:"required,min=1"`
}

type PresignResponse struct {
	Attachment AttachmentResponse `json:"attachment"`
	UploadURL  string             `json:"upload_url"`
	ExpiresIn  int                `json:"expires_in"`
}

type AttachmentResponse struct {
	ID          uuid.UUID  `json:"id"`
	RoomID      uuid.UUID  `json:"room_id"`
	UploaderID  uuid.UUID  `json:"uploader_id"`
	MessageID   *uuid.UUID `json:"message_id,omitempty"`
	Filename    string     `json:"filename"`
	ContentType string     `json:"content_type"`
	SizeBytes   int64      `json:"size_bytes"`
	Status      Status     `json:"status"`
	DownloadURL string     `json:"download_url,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func toResponse(a *Attachment, downloadURL string) AttachmentResponse {
	return AttachmentResponse{
		ID:          a.ID,
		RoomID:      a.RoomID,
		UploaderID:  a.UploaderID,
		MessageID:   a.MessageID,
		Filename:    a.Filename,
		ContentType: a.ContentType,
		SizeBytes:   a.SizeBytes,
		Status:      a.Status,
		DownloadURL: downloadURL,
		CreatedAt:   a.CreatedAt.UTC(),
	}
}
