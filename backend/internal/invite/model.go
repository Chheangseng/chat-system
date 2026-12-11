package invite

import (
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
	"github.com/google/uuid"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusAccepted Status = "accepted"
	StatusDeclined Status = "declined"
	StatusRevoked  Status = "revoked"
)

type RoomInvite struct {
	model.BaseModel
	RoomID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"room_id"`
	InviterID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"inviter_id"`
	InviteeID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"invitee_id"`
	Status      Status     `gorm:"size:16;not null;index" json:"status"`
	RespondedAt *time.Time `gorm:"type:timestamptz" json:"responded_at,omitempty"`
}
