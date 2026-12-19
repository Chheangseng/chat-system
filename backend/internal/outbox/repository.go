package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type EnqueueInput struct {
	EventType     string
	AggregateType string
	AggregateID   uuid.UUID
	RoomID        *uuid.UUID
	ActorID       *uuid.UUID
	Payload       any
}

// EnqueueTx writes an outbox event inside the caller's database transaction so
// state mutations and downstream notifications/audit logs commit atomically.
func EnqueueTx(ctx context.Context, tx *gorm.DB, in EnqueueInput) error {
	raw, err := json.Marshal(in.Payload)
	if err != nil {
		return fmt.Errorf("marshal outbox payload: %w", err)
	}
	now := time.Now().UTC()
	evt := &Event{
		EventType:     in.EventType,
		AggregateType: in.AggregateType,
		AggregateID:   in.AggregateID,
		RoomID:        in.RoomID,
		ActorID:       in.ActorID,
		Payload:       raw,
		Status:        StatusPending,
		NextAttemptAt: now,
		CreatedAt:     now,
	}
	return tx.WithContext(ctx).Create(evt).Error
}

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// ClaimBatch atomically claims up to batchSize pending outbox events using SKIP LOCKED
// so multiple API replicas can run dispatchers concurrently without double-delivery.
func (r *Repository) ClaimBatch(ctx context.Context, batchSize int) ([]Event, error) {
	var events []Event
	err := r.db.WithContext(ctx).Raw(`
		WITH cte AS (
			SELECT id
			FROM outbox_events
			WHERE status = ? AND next_attempt_at <= NOW()
			ORDER BY next_attempt_at ASC, id ASC
			LIMIT ?
			FOR UPDATE SKIP LOCKED
		)
		UPDATE outbox_events e
		SET status = ?, attempts = e.attempts + 1
		FROM cte
		WHERE e.id = cte.id
		RETURNING e.*
	`, StatusPending, batchSize, StatusProcessing).Scan(&events).Error
	return events, err
}

func (r *Repository) MarkSent(ctx context.Context, id int64) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).Model(&Event{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":       StatusSent,
			"processed_at": now,
			"last_error":   nil,
		}).Error
}

func (r *Repository) MarkRetryOrFailed(ctx context.Context, id int64, attempts, maxAttempts int, errMsg string) error {
	status := StatusPending
	if attempts >= maxAttempts {
		status = StatusFailed
	}
	backoff := time.Duration(1<<min(attempts, 6)) * time.Second
	return r.db.WithContext(ctx).Model(&Event{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":          status,
			"last_error":      errMsg,
			"next_attempt_at": time.Now().UTC().Add(backoff),
		}).Error
}

func (r *Repository) WriteAuditLog(ctx context.Context, evt Event) error {
	targetID := evt.AggregateID
	return r.db.WithContext(ctx).Create(&AuditLog{
		EventType: evt.EventType,
		RoomID:    evt.RoomID,
		ActorID:   evt.ActorID,
		TargetID:  &targetID,
		Payload:   evt.Payload,
		CreatedAt: evt.CreatedAt,
	}).Error
}

func (r *Repository) ListActiveWebhooks(ctx context.Context, roomID uuid.UUID) ([]RoomWebhook, error) {
	var hooks []RoomWebhook
	err := r.db.WithContext(ctx).
		Where("room_id = ? AND enabled = true", roomID).
		Find(&hooks).Error
	return hooks, err
}
