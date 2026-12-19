package room

import (
	"fmt"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
	"github.com/google/uuid"
)

type RoomType string

const (
	RoomTypeDirect RoomType = "direct"
	RoomTypeGroup  RoomType = "group"
)

type RoomVisibility string

const (
	VisibilityPrivate RoomVisibility = "private"
	VisibilityPublic  RoomVisibility = "public"
)

type RoomStatus string

const (
	StatusActive   RoomStatus = "active"
	StatusFrozen   RoomStatus = "frozen"
	StatusArchived RoomStatus = "archived"
)

type MemberRole string

const (
	RoleOwner  MemberRole = "owner"
	RoleAdmin  MemberRole = "admin"
	RoleMember MemberRole = "member"
)

func (r MemberRole) Power() int {
	switch r {
	case RoleOwner:
		return 100
	case RoleAdmin:
		return 50
	case RoleMember:
		return 10
	default:
		return 0
	}
}

func (r MemberRole) IsValid() bool {
	return r == RoleOwner || r == RoleAdmin || r == RoleMember
}

type Room struct {
	model.BaseModel
	Type          RoomType       `gorm:"size:16;not null" json:"type"`
	Visibility    RoomVisibility `gorm:"size:16;not null;default:'private'" json:"visibility"`
	Status        RoomStatus     `gorm:"size:16;not null;default:'active'" json:"status"`
	Name          string         `gorm:"size:100" json:"name,omitempty"`
	Description   *string        `gorm:"type:text" json:"description,omitempty"`
	DirectKey     *string        `gorm:"size:80" json:"-"`
	LastSeq       int64          `gorm:"not null;default:0" json:"last_seq"`
	LastMessageAt *time.Time     `gorm:"type:timestamptz" json:"last_message_at,omitempty"`
	FrozenAt      *time.Time     `gorm:"type:timestamptz" json:"frozen_at,omitempty"`
	ArchivedAt    *time.Time     `gorm:"type:timestamptz" json:"archived_at,omitempty"`
	Members       []RoomMember   `gorm:"foreignKey:RoomID" json:"members,omitempty"`
}

type RoomMember struct {
	model.BaseModel
	RoomID           uuid.UUID  `gorm:"type:uuid;not null;index" json:"room_id"`
	UserID           uuid.UUID  `gorm:"type:uuid;not null;index" json:"user_id"`
	Role             MemberRole `gorm:"size:16;not null" json:"role"`
	JoinedAt         time.Time  `gorm:"type:timestamptz;not null" json:"joined_at"`
	MutedUntil       *time.Time `gorm:"type:timestamptz" json:"muted_until,omitempty"`
	BannedAt         *time.Time `gorm:"type:timestamptz" json:"banned_at,omitempty"`
	BannedBy         *uuid.UUID `gorm:"type:uuid" json:"banned_by,omitempty"`
	BanReason        *string    `gorm:"type:text" json:"ban_reason,omitempty"`
	LeftAt           *time.Time `gorm:"type:timestamptz" json:"left_at,omitempty"`
	LastDeliveredSeq int64      `gorm:"not null;default:0" json:"last_delivered_seq"`
	LastReadSeq      int64      `gorm:"not null;default:0" json:"last_read_seq"`
	LastReadAt       *time.Time `gorm:"type:timestamptz" json:"last_read_at,omitempty"`
}

func (m *RoomMember) IsActive() bool {
	return m.LeftAt == nil && m.BannedAt == nil
}

func (m *RoomMember) IsMuted(now time.Time) bool {
	return m.MutedUntil != nil && m.MutedUntil.After(now)
}

// BuildDirectKey returns a deterministic key for a pair of users so at most one
// active 1-on-1 room can exist between them regardless of who initiates it.
func BuildDirectKey(a, b uuid.UUID) string {
	sa, sb := a.String(), b.String()
	if sa <= sb {
		return fmt.Sprintf("%s:%s", sa, sb)
	}
	return fmt.Sprintf("%s:%s", sb, sa)
}
