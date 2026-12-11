package model

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type actorIDContextKey struct{}

// WithActorID stores the authenticated user ID in ctx for audit fields.
func WithActorID(ctx context.Context, actorID uuid.UUID) context.Context {
	return context.WithValue(ctx, actorIDContextKey{}, actorID)
}

// ActorIDFromContext extracts the actor user ID from ctx if present.
func ActorIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	if ctx == nil {
		return uuid.Nil, false
	}
	id, ok := ctx.Value(actorIDContextKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// BaseModel provides a PostgreSQL 18 native UUID v7 primary key, UTC timestamps,
// and audit actor fields (CreatedBy, UpdatedBy) without soft delete.
type BaseModel struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey;default:uuidv7()" json:"id"`
	CreatedAt time.Time  `gorm:"type:timestamptz;not null" json:"created_at"`
	CreatedBy *uuid.UUID `gorm:"type:uuid;index" json:"created_by,omitempty"`
	UpdatedAt time.Time  `gorm:"type:timestamptz;not null" json:"updated_at"`
	UpdatedBy *uuid.UUID `gorm:"type:uuid;index" json:"updated_by,omitempty"`
}

func (b *BaseModel) BeforeCreate(tx *gorm.DB) error {
	if actorID, ok := ActorIDFromContext(tx.Statement.Context); ok {
		if b.CreatedBy == nil {
			b.CreatedBy = &actorID
		}
		if b.UpdatedBy == nil {
			b.UpdatedBy = &actorID
		}
	}
	return nil
}

func (b *BaseModel) BeforeUpdate(tx *gorm.DB) error {
	if actorID, ok := ActorIDFromContext(tx.Statement.Context); ok {
		b.UpdatedBy = &actorID
		tx.Statement.SetColumn("updated_by", actorID)
	}
	return nil
}

// SoftDelete is an opt-in mixin for models that require soft-delete support.
type SoftDelete struct {
	DeletedAt gorm.DeletedAt `gorm:"type:timestamptz;index" json:"deleted_at,omitempty"`
	DeletedBy *uuid.UUID     `gorm:"type:uuid;index" json:"deleted_by,omitempty"`
}

func (s *SoftDelete) BeforeDelete(tx *gorm.DB) error {
	if actorID, ok := ActorIDFromContext(tx.Statement.Context); ok {
		s.DeletedBy = &actorID
		tx.Statement.SetColumn("deleted_by", actorID)
	}
	return nil
}
