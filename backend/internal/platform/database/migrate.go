package database

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate runs GORM AutoMigrate on the provided domain models and ensures
// PostgreSQL 18 partial unique indexes exist for active direct rooms,
// room memberships, and pending invites.
func Migrate(db *gorm.DB, models ...any) error {
	if err := db.AutoMigrate(models...); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}

	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username_active
		 ON users (username)
		 WHERE deleted_at IS NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_active
		 ON users (email)
		 WHERE deleted_at IS NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_rooms_direct_key_active
		 ON rooms (direct_key)
		 WHERE type = 'direct'`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_room_members_room_user_active
		 ON room_members (room_id, user_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_room_invites_pending_unique
		 ON room_invites (room_id, invitee_id)
		 WHERE status = 'pending'`,
		`CREATE INDEX IF NOT EXISTS idx_messages_room_id_id_desc
		 ON messages (room_id, id DESC)`,
	}

	for _, stmt := range indexes {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("create partial unique index: %w", err)
		}
	}

	return nil
}
