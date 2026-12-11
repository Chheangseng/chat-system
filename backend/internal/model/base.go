package model

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BaseModel provides a UUID v7 primary key and standard timestamps for all models.
// PostgreSQL 18 natively supports uuidv7() as a column default, and BeforeCreate
// ensures every GORM insert always receives a valid UUID v7.
type BaseModel struct {
	ID        uuid.UUID      `gorm:"type:uuid;primaryKey;default:uuidv7()" json:"id"`
	CreatedAt time.Time      `gorm:"type:timestamptz;not null" json:"created_at"`
	UpdatedAt time.Time      `gorm:"type:timestamptz;not null" json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (b *BaseModel) BeforeCreate(_ *gorm.DB) error {
	if b.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("generate uuid v7: %w", err)
		}
		b.ID = id
		return nil
	}

	if b.ID.Version() != 7 {
		return fmt.Errorf("invalid id version %d: id must be UUID v7", b.ID.Version())
	}

	return nil
}
