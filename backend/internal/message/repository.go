package message

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrMessageNotFound  = errors.New("message not found")
	ErrNotMessageSender = errors.New("only the message sender can perform this action")
	ErrEmptyMessage     = errors.New("message content cannot be empty")
	ErrMessageTooLong   = errors.New("message content exceeds 4000 characters")
)

type Repository interface {
	DB() *gorm.DB
	Create(ctx context.Context, msg *Message) error
	NextRoomSeqTx(ctx context.Context, tx *gorm.DB, roomID uuid.UUID, now time.Time) (int64, string, error)
	CreateTx(ctx context.Context, tx *gorm.DB, msg *Message) error
	FindByID(ctx context.Context, roomID, messageID uuid.UUID) (*Message, error)
	FindByClientMsgID(ctx context.Context, roomID, senderID uuid.UUID, clientMsgID string) (*Message, error)
	ExistsActiveInRoom(ctx context.Context, roomID, messageID uuid.UUID) (bool, error)
	ListByRoomCursor(ctx context.Context, roomID uuid.UUID, search string, beforeID *uuid.UUID, limit int) ([]Message, error)
	ListByRoomSeqCursor(ctx context.Context, roomID uuid.UUID, search string, beforeSeq int64, limit int) ([]Message, error)
	ListSinceSeq(ctx context.Context, roomID uuid.UUID, afterSeq int64, limit int) ([]Message, int64, error)
	UpdateContent(ctx context.Context, roomID, messageID uuid.UUID, content string) (*Message, error)
	UpdateContentBySender(ctx context.Context, roomID, messageID, senderID uuid.UUID, content string) (*Message, error)
	SoftDelete(ctx context.Context, roomID, messageID uuid.UUID) error
	SoftDeleteTx(ctx context.Context, tx *gorm.DB, roomID, messageID, actorID uuid.UUID) error
	UpsertReaction(ctx context.Context, rx *Reaction) error
	DeleteReaction(ctx context.Context, roomID, messageID, userID uuid.UUID, emoji string) error
	ListReactionsByMessageIDs(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID][]ReactionSummary, error)
}

type GormRepository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) DB() *gorm.DB {
	return r.db
}

func (r *GormRepository) Create(ctx context.Context, msg *Message) error {
	return r.db.WithContext(ctx).Create(msg).Error
}

// NextRoomSeqTx atomically increments rooms.last_seq and returns (seq, status, err).
// Uses a single UPDATE ... RETURNING to combine row lock, status read, and monotonic seq allocation.
func (r *GormRepository) NextRoomSeqTx(ctx context.Context, tx *gorm.DB, roomID uuid.UUID, now time.Time) (int64, string, error) {
	type seqRow struct {
		LastSeq int64
		Status  string
	}
	var out seqRow
	res := tx.WithContext(ctx).Raw(`
		UPDATE rooms
		SET last_seq = last_seq + 1,
		    last_message_at = ?,
		    updated_at = ?
		WHERE id = ?
		RETURNING last_seq, status
	`, now, now, roomID).Scan(&out)
	if res.Error != nil {
		return 0, "", res.Error
	}
	if res.RowsAffected == 0 {
		return 0, "", gorm.ErrRecordNotFound
	}
	return out.LastSeq, out.Status, nil
}

func (r *GormRepository) CreateTx(ctx context.Context, tx *gorm.DB, msg *Message) error {
	return tx.WithContext(ctx).Create(msg).Error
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

func (r *GormRepository) FindByClientMsgID(ctx context.Context, roomID, senderID uuid.UUID, clientMsgID string) (*Message, error) {
	var msg Message
	if err := r.db.WithContext(ctx).
		Where("room_id = ? AND sender_id = ? AND client_msg_id = ?", roomID, senderID, clientMsgID).
		First(&msg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMessageNotFound
		}
		return nil, err
	}
	return &msg, nil
}

func (r *GormRepository) ExistsActiveInRoom(ctx context.Context, roomID, messageID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.WithContext(ctx).
		Raw("SELECT EXISTS(SELECT 1 FROM messages WHERE id = ? AND room_id = ? AND deleted_at IS NULL)", messageID, roomID).
		Scan(&exists).Error
	return exists, err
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

// ListByRoomSeqCursor uses the strict monotonic (room_id, seq DESC) partial covering index.
func (r *GormRepository) ListByRoomSeqCursor(ctx context.Context, roomID uuid.UUID, search string, beforeSeq int64, limit int) ([]Message, error) {
	query := r.db.WithContext(ctx).Where("room_id = ?", roomID)
	if search != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
		pattern := "%" + escaped + "%"
		query = query.Where(`content ILIKE ? ESCAPE '\'`, pattern)
	}
	if beforeSeq > 0 {
		query = query.Where("seq < ?", beforeSeq)
	}
	var msgs []Message
	if err := query.Order("seq DESC").Limit(limit).Find(&msgs).Error; err != nil {
		return nil, err
	}
	return msgs, nil
}

// ListSinceSeq fetches missed messages strictly after afterSeq in ascending order for reconnection catch-up.
func (r *GormRepository) ListSinceSeq(ctx context.Context, roomID uuid.UUID, afterSeq int64, limit int) ([]Message, int64, error) {
	var msgs []Message
	if err := r.db.WithContext(ctx).
		Where("room_id = ? AND seq > ?", roomID, afterSeq).
		Order("seq ASC").
		Limit(limit).
		Find(&msgs).Error; err != nil {
		return nil, 0, err
	}
	var latestSeq int64
	if err := r.db.WithContext(ctx).Raw("SELECT last_seq FROM rooms WHERE id = ?", roomID).Scan(&latestSeq).Error; err != nil {
		return nil, 0, err
	}
	return msgs, latestSeq, nil
}

func (r *GormRepository) UpdateContent(ctx context.Context, roomID, messageID uuid.UUID, content string) (*Message, error) {
	now := time.Now().UTC()
	var msg Message
	res := r.db.WithContext(ctx).Raw(`
		UPDATE messages
		SET content = ?, edited_at = ?, updated_at = ?
		WHERE id = ? AND room_id = ? AND deleted_at IS NULL
		RETURNING *
	`, content, now, now, messageID, roomID).Scan(&msg)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrMessageNotFound
	}
	return &msg, nil
}

// UpdateContentBySender updates and returns the row in a single DB round trip.
func (r *GormRepository) UpdateContentBySender(ctx context.Context, roomID, messageID, senderID uuid.UUID, content string) (*Message, error) {
	now := time.Now().UTC()
	var msg Message
	res := r.db.WithContext(ctx).Raw(`
		UPDATE messages
		SET content = ?, edited_at = ?, updated_at = ?, updated_by = ?
		WHERE id = ? AND room_id = ? AND sender_id = ? AND deleted_at IS NULL
		RETURNING *
	`, content, now, now, senderID, messageID, roomID, senderID).Scan(&msg)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		// Disambiguate missing message vs wrong sender.
		existing, err := r.FindByID(ctx, roomID, messageID)
		if err != nil {
			return nil, err
		}
		if existing.SenderID != senderID {
			return nil, ErrNotMessageSender
		}
		return nil, ErrMessageNotFound
	}
	return &msg, nil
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

func (r *GormRepository) SoftDeleteTx(ctx context.Context, tx *gorm.DB, roomID, messageID, actorID uuid.UUID) error {
	now := time.Now().UTC()
	res := tx.WithContext(ctx).Model(&Message{}).
		Where("id = ? AND room_id = ? AND deleted_at IS NULL", messageID, roomID).
		Updates(map[string]any{
			"deleted_at": now,
			"deleted_by": actorID,
			"updated_at": now,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrMessageNotFound
	}
	return nil
}

func (r *GormRepository) UpsertReaction(ctx context.Context, rx *Reaction) error {
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "message_id"}, {Name: "user_id"}, {Name: "emoji"}},
			DoNothing: true,
		}).
		Create(rx).Error
}

func (r *GormRepository) DeleteReaction(ctx context.Context, roomID, messageID, userID uuid.UUID, emoji string) error {
	return r.db.WithContext(ctx).
		Where("room_id = ? AND message_id = ? AND user_id = ? AND emoji = ?", roomID, messageID, userID, emoji).
		Delete(&Reaction{}).Error
}

func (r *GormRepository) ListReactionsByMessageIDs(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID][]ReactionSummary, error) {
	out := make(map[uuid.UUID][]ReactionSummary)
	if len(messageIDs) == 0 {
		return out, nil
	}
	var rows []Reaction
	if err := r.db.WithContext(ctx).
		Select("message_id", "user_id", "emoji").
		Where("message_id IN ?", messageIDs).
		Order("created_at ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}

	type key struct {
		msgID uuid.UUID
		emoji string
	}
	idx := make(map[key]int)
	for _, r := range rows {
		k := key{msgID: r.MessageID, emoji: r.Emoji}
		if pos, ok := idx[k]; ok {
			s := &out[r.MessageID][pos]
			s.Count++
			s.UserIDs = append(s.UserIDs, r.UserID)
		} else {
			idx[k] = len(out[r.MessageID])
			out[r.MessageID] = append(out[r.MessageID], ReactionSummary{
				Emoji:   r.Emoji,
				Count:   1,
				UserIDs: []uuid.UUID{r.UserID},
			})
		}
	}
	return out, nil
}
