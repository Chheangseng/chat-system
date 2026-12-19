package attachment

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrNotFound = errors.New("attachment not found")

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, a *Attachment) error {
	return r.db.WithContext(ctx).Create(a).Error
}

func (r *Repository) FindByID(ctx context.Context, id uuid.UUID) (*Attachment, error) {
	var a Attachment
	if err := r.db.WithContext(ctx).First(&a, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *Repository) MarkReady(ctx context.Context, id uuid.UUID, sizeBytes int64, contentType, etag string) (*Attachment, error) {
	now := time.Now().UTC()
	var updated Attachment
	res := r.db.WithContext(ctx).Raw(`
		UPDATE attachments
		SET status = ?, size_bytes = ?, content_type = ?, etag = ?, completed_at = ?, updated_at = ?
		WHERE id = ? AND status IN (?, ?)
		RETURNING *
	`, StatusReady, sizeBytes, contentType, etag, now, now, id, StatusPending, StatusReady).Scan(&updated)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return &updated, nil
}

func (r *Repository) MarkRejected(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Model(&Attachment{}).
		Where("id = ?", id).
		Updates(map[string]any{"status": StatusRejected, "updated_at": time.Now().UTC()}).Error
}

// AttachToMessageTx atomically links ready attachments owned by uploaderID in roomID to messageID.
func (r *Repository) AttachToMessageTx(ctx context.Context, tx *gorm.DB, roomID, uploaderID, messageID uuid.UUID, attachmentIDs []uuid.UUID) ([]Attachment, error) {
	if len(attachmentIDs) == 0 {
		return nil, nil
	}
	var updated []Attachment
	err := tx.WithContext(ctx).Raw(`
		UPDATE attachments
		SET message_id = ?, status = ?, updated_at = NOW()
		WHERE id IN ? AND room_id = ? AND uploader_id = ? AND status = ? AND message_id IS NULL
		RETURNING *
	`, messageID, StatusAttached, attachmentIDs, roomID, uploaderID, StatusReady).Scan(&updated).Error
	return updated, err
}

func (r *Repository) FindByMessageIDs(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID][]Attachment, error) {
	out := make(map[uuid.UUID][]Attachment)
	if len(messageIDs) == 0 {
		return out, nil
	}
	var rows []Attachment
	if err := r.db.WithContext(ctx).
		Where("message_id IN ? AND status = ?", messageIDs, StatusAttached).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.MessageID != nil {
			out[*row.MessageID] = append(out[*row.MessageID], row)
		}
	}
	return out, nil
}
