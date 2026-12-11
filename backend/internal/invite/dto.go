package invite

import (
	"time"

	"github.com/google/uuid"
)

type CreateInviteRequest struct {
	InviteeID uuid.UUID `json:"invitee_id" binding:"required"`
}

type InviteResponse struct {
	ID          uuid.UUID  `json:"id"`
	RoomID      uuid.UUID  `json:"room_id"`
	InviterID   uuid.UUID  `json:"inviter_id"`
	InviteeID   uuid.UUID  `json:"invitee_id"`
	Status      Status     `json:"status"`
	RespondedAt *time.Time `json:"responded_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type ListInvitesResponse struct {
	Invites    []InviteResponse `json:"invites"`
	NextCursor *uuid.UUID       `json:"next_cursor,omitempty"`
	HasMore    bool             `json:"has_more"`
}

func toInviteResponse(inv *RoomInvite) InviteResponse {
	var respondedAt *time.Time
	if inv.RespondedAt != nil {
		t := inv.RespondedAt.UTC()
		respondedAt = &t
	}
	return InviteResponse{
		ID:          inv.ID,
		RoomID:      inv.RoomID,
		InviterID:   inv.InviterID,
		InviteeID:   inv.InviteeID,
		Status:      inv.Status,
		RespondedAt: respondedAt,
		CreatedAt:   inv.CreatedAt.UTC(),
	}
}
