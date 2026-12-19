package main

import (
	"fmt"
	"log"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/attachment"
	"github.com/Chheangseng/chat-system/backend/internal/invite"
	"github.com/Chheangseng/chat-system/backend/internal/message"
	"github.com/Chheangseng/chat-system/backend/internal/outbox"
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/config"
	"github.com/Chheangseng/chat-system/backend/internal/platform/database"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/Chheangseng/chat-system/backend/internal/user"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	if err := database.Migrate(
		db,
		&user.User{},
		&room.Room{},
		&room.RoomMember{},
		&invite.RoomInvite{},
		&message.Message{},
		&message.Reaction{},
		&attachment.Attachment{},
		&outbox.Event{},
		&outbox.AuditLog{},
		&outbox.RoomWebhook{},
	); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	hash, err := auth.HashPassword("password123")
	if err != nil {
		log.Fatalf("hash: %v", err)
	}

	// Create 3 demo users idempotently.
	demos := []user.User{
		{Username: "alice", Name: ptr("Alice Chen"), Email: "alice@example.com", PasswordHash: hash},
		{Username: "bob", Name: ptr("Bob Patel"), Email: "bob@example.com", PasswordHash: hash},
		{Username: "carol", Name: ptr("Carol Diaz"), Email: "carol@example.com", PasswordHash: hash},
	}
	for i := range demos {
		var existing user.User
		if err := db.Where("LOWER(username) = ?", demos[i].Username).First(&existing).Error; err == nil {
			demos[i] = existing
			continue
		}
		if err := db.Create(&demos[i]).Error; err != nil {
			log.Fatalf("create user %s: %v", demos[i].Username, err)
		}
	}

	// Create a public #general room if absent.
	var gen room.Room
	if err := db.Where("name = ? AND visibility = ?", "general", room.VisibilityPublic).First(&gen).Error; err != nil {
		gen = room.Room{
			Type:        room.RoomTypeGroup,
			Visibility:  room.VisibilityPublic,
			Status:      room.StatusActive,
			Name:        "general",
			Description: ptr("Company-wide public announcements and discussion"),
		}
		if err := db.Create(&gen).Error; err != nil {
			log.Fatalf("create room: %v", err)
		}
		now := time.Now().UTC()
		members := []room.RoomMember{
			{RoomID: gen.ID, UserID: demos[0].ID, Role: room.RoleOwner, JoinedAt: now},
			{RoomID: gen.ID, UserID: demos[1].ID, Role: room.RoleAdmin, JoinedAt: now},
			{RoomID: gen.ID, UserID: demos[2].ID, Role: room.RoleMember, JoinedAt: now},
		}
		if err := db.Create(&members).Error; err != nil {
			log.Fatalf("create members: %v", err)
		}
	}

	// Seed 20,000 messages in batches for realistic EXPLAIN (ANALYZE, BUFFERS) benchmarking.
	var count int64
	db.Model(&message.Message{}).Where("room_id = ?", gen.ID).Count(&count)
	const target = 20000
	if count < target {
		batch := make([]message.Message, 0, 1000)
		for seq := count + 1; seq <= target; seq++ {
			sender := demos[int(seq)%len(demos)].ID
			batch = append(batch, message.Message{
				RoomID:   gen.ID,
				SenderID: sender,
				Seq:      seq,
				Kind:     message.KindText,
				Content:  fmt.Sprintf("Seeded benchmark message #%d discussing distributed systems latency and PostgreSQL indexing", seq),
			})
			if len(batch) == 1000 {
				if err := db.Create(&batch).Error; err != nil {
					log.Fatalf("seed batch: %v", err)
				}
				batch = batch[:0]
			}
		}
		if len(batch) > 0 {
			if err := db.Create(&batch).Error; err != nil {
				log.Fatalf("seed tail: %v", err)
			}
		}
		db.Model(&room.Room{}).Where("id = ?", gen.ID).Updates(map[string]any{
			"last_seq":        target,
			"last_message_at": time.Now().UTC(),
		})
	}

	log.Printf("seed complete: room=%s messages>=%d", gen.ID, target)
}

func ptr(s string) *string { return &s }
