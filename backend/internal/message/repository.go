package message

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrMessageNotFound   = errors.New("message not found")
	ErrNotMessageSender  = errors.New("only the message sender can delete this message")
	ErrEmptyMessage      = errors.New("message content cannot be empty")
	ErrMessageTooLong    = errors.New("message content exceeds 4000 characters")
)

type Repository interface {
	Create(ctx context.Context, msg *Message) error
	FindByID(ctx context.Context, roomID, messageID uuid.UUID) (*Message, error)
	ListByRoomCursor(ctx context.Context, roomID uuid.UUID, search string, beforeID *uuid.UUID, limit int) ([]Message, error)
	UpdateContent(ctx context.Context, roomID, messageID uuid.UUID, content string) (*Message, error)
	SoftDelete(ctx context.Context, roomID, messageID uuid.UUID) error
}

type GormRepository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Create(ctx context.Context, msg *Message) error {
	return r.db.WithContext(ctx).Create(msg).Error
}

func (r *GormRepository) FindByID(ctx context.Context, roomID, messageID uuid.UUID) (*Message, error) {
	var msg Message
	if err := r.db.WithContext(ctx).
		Where("id = ? AND room_id = ?", messageID, roomID).
		First(&msg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMessageNotFound
		}
		return nil, err
	}
	return &msg, nil
}

// ListByRoomCursor leverages PostgreSQL 18 UUID v7 monotonic ordering on the primary key.
func (r *GormRepository) ListByRoomCursor(ctx context.Context, roomID uuid.UUID, search string, beforeID *uuid.UUID, limit int) ([]Message, error) {
	query := r.db.WithContext(ctx).Where("room_id = ?", roomID)
	if search != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
		pattern := "%" + escaped + "%"
		query = query.Where(`content ILIKE ? ESCAPE '\'`, pattern)
	}
	if beforeID != nil && *beforeID != uuid.Nil {
		query = query.Where("id < ?", *beforeID)
	}

	var msgs []Message
	if err := query.Order("id DESC").Limit(limit).Find(&msgs).Error; err != nil {
		return nil, err
	}
	return msgs, nil
}

func (r *GormRepository) UpdateContent(ctx context.Context, roomID, messageID uuid.UUID, content string) (*Message, error) {
	res := r.db.WithContext(ctx).
		Model(&Message{}).
		Where("id = ? AND room_id = ?", messageID, roomID).
		Update("content", content)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrMessageNotFound
	}
	return r.FindByID(ctx, roomID, messageID)
}

func (r *GormRepository) SoftDelete(ctx context.Context, roomID, messageID uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Where("id = ? AND room_id = ?", messageID, roomID).
		Delete(&Message{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrMessageNotFound
	}
	return nil
}
