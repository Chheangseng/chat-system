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

type MemberRole string

const (
	RoleOwner  MemberRole = "owner"
	RoleMember MemberRole = "member"
)

type Room struct {
	model.BaseModel
	Type      RoomType     `gorm:"size:16;not null" json:"type"`
	Name      string       `gorm:"size:100" json:"name,omitempty"`
	DirectKey *string      `gorm:"size:80" json:"-"`
	CreatedBy uuid.UUID    `gorm:"type:uuid;not null;index" json:"created_by"`
	Members   []RoomMember `gorm:"foreignKey:RoomID" json:"members,omitempty"`
}

type RoomMember struct {
	model.BaseModel
	RoomID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"room_id"`
	UserID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"user_id"`
	Role     MemberRole `gorm:"size:16;not null" json:"role"`
	JoinedAt time.Time  `gorm:"type:timestamptz;not null" json:"joined_at"`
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
