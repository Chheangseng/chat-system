package database

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate runs GORM AutoMigrate on the provided domain models and ensures
// PostgreSQL 18 extensions, backfills, partial unique indexes, and hot-path
// covering/trigram indexes exist idempotently.
func Migrate(db *gorm.DB, models ...any) error {
	// Best-effort pg_trgm for fast ILIKE substring search.
	if err := db.Exec(`CREATE EXTENSION IF NOT EXISTS pg_trgm`).Error; err != nil {
		return fmt.Errorf("create pg_trgm extension: %w", err)
	}

	if err := db.AutoMigrate(models...); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}

	// Safe additive backfills for existing rows before unique constraints are added.
	backfills := []string{
		`UPDATE rooms SET visibility = 'private' WHERE visibility IS NULL OR visibility = ''`,
		`UPDATE rooms SET status = 'active' WHERE status IS NULL OR status = ''`,
		`UPDATE messages SET kind = 'text' WHERE kind IS NULL OR kind = ''`,
		// Backfill monotonic per-room seq for any legacy messages with seq = 0.
		`WITH ranked AS (
			SELECT id, room_id,
			       COALESCE((SELECT MAX(seq) FROM messages m2 WHERE m2.room_id = messages.room_id AND m2.seq > 0), 0)
			       + ROW_NUMBER() OVER (PARTITION BY room_id ORDER BY id ASC) AS new_seq
			FROM messages
			WHERE seq = 0
		)
		UPDATE messages m
		SET seq = r.new_seq
		FROM ranked r
		WHERE m.id = r.id`,
		// Sync rooms.last_seq and rooms.last_message_at from messages.
		`UPDATE rooms r
		SET last_seq = sub.max_seq,
		    last_message_at = COALESCE(r.last_message_at, sub.max_created_at)
		FROM (
			SELECT room_id, MAX(seq) AS max_seq, MAX(created_at) AS max_created_at
			FROM messages
			GROUP BY room_id
		) sub
		WHERE r.id = sub.room_id AND r.last_seq < sub.max_seq`,
	}

	for _, stmt := range backfills {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("run migration backfill: %w", err)
		}
	}

	indexes := []string{
		// Users: case-insensitive active uniqueness + fast trigram search.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username_active
		 ON users (LOWER(username))
		 WHERE deleted_at IS NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_active
		 ON users (LOWER(email))
		 WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_users_search_trgm
		 ON users USING GIN ((COALESCE(name, '') || ' ' || username || ' ' || email) gin_trgm_ops)
		 WHERE deleted_at IS NULL`,

		// Rooms: unique direct pair + discovery + recency ordering.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_rooms_direct_key_active
		 ON rooms (direct_key)
		 WHERE type = 'direct'`,
		`CREATE INDEX IF NOT EXISTS idx_rooms_public_discovery
		 ON rooms (id DESC)
		 WHERE type = 'group' AND visibility = 'public' AND status <> 'archived'`,
		`CREATE INDEX IF NOT EXISTS idx_rooms_name_trgm
		 ON rooms USING GIN (name gin_trgm_ops)`,

		// Room members: unique pair (preserves bans/soft-leave) + active lookups.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_room_members_room_user_active
		 ON room_members (room_id, user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_room_members_user_active
		 ON room_members (user_id, room_id DESC)
		 WHERE left_at IS NULL AND banned_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_room_members_room_active
		 ON room_members (room_id, user_id)
		 WHERE left_at IS NULL AND banned_at IS NULL`,

		// Invites: at most one pending invite per (room, invitee).
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_room_invites_pending_unique
		 ON room_invites (room_id, invitee_id)
		 WHERE status = 'pending'`,
		`CREATE INDEX IF NOT EXISTS idx_room_invites_invitee_pending
		 ON room_invites (invitee_id, id DESC)
		 WHERE status = 'pending'`,
		`CREATE INDEX IF NOT EXISTS idx_room_invites_room_id_desc
		 ON room_invites (room_id, id DESC)`,

		// Messages: strict monotonic seq, idempotent client_msg_id, active history, trigram search.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_messages_room_seq_unique
		 ON messages (room_id, seq)
		 WHERE seq > 0`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_messages_room_sender_client_msg
		 ON messages (room_id, sender_id, client_msg_id)
		 WHERE client_msg_id IS NOT NULL AND client_msg_id <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_messages_room_seq_desc_active
		 ON messages (room_id, seq DESC)
		 WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_messages_room_id_id_desc
		 ON messages (room_id, id DESC)
		 WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_messages_reply_to
		 ON messages (reply_to_id)
		 WHERE reply_to_id IS NOT NULL AND deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_messages_content_trgm
		 ON messages USING GIN (content gin_trgm_ops)
		 WHERE deleted_at IS NULL`,

		// Reactions: idempotent unique (message, user, emoji).
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_message_reactions_unique
		 ON message_reactions (message_id, user_id, emoji)`,
		`CREATE INDEX IF NOT EXISTS idx_message_reactions_room_message
		 ON message_reactions (room_id, message_id)`,

		// Attachments: lookup by message or uploader.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_attachments_object_key
		 ON attachments (object_key)`,
		`CREATE INDEX IF NOT EXISTS idx_attachments_message_id
		 ON attachments (message_id)
		 WHERE message_id IS NOT NULL`,

		// Outbox: fast SKIP LOCKED claim index.
		`CREATE INDEX IF NOT EXISTS idx_outbox_pending_poll
		 ON outbox_events (next_attempt_at ASC, id ASC)
		 WHERE status = 'pending'`,

		// Audit logs: room history index.
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_room_created
		 ON audit_logs (room_id, id DESC)`,
	}

	for _, stmt := range indexes {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("create index (%s): %w", stmt, err)
		}
	}

	return nil
}
