package room

import (
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/google/uuid"
)

type ListRoomsQuery struct {
	httpx.CursorQuery
	Q    string `form:"q" binding:"omitempty,max=100"`
	Type string `form:"type" binding:"omitempty,oneof=all direct group"`
}

type CreateDirectRoomRequest struct {
	TargetUserID uuid.UUID `json:"target_user_id" binding:"required"`
}

type CreateGroupRoomRequest struct {
	Name       string      `json:"name" binding:"required,min=1,max=100"`
	InviteeIDs []uuid.UUID `json:"invitee_ids" binding:"omitempty,max=50"`
}

type MemberResponse struct {
	UserID   uuid.UUID  `json:"user_id"`
	Role     MemberRole `json:"role"`
	JoinedAt time.Time  `json:"joined_at"`
}

type RoomResponse struct {
	ID        uuid.UUID        `json:"id"`
	Type      RoomType         `json:"type"`
	Name      string           `json:"name,omitempty"`
	CreatedBy *uuid.UUID       `json:"created_by,omitempty"`
	CreatedAt time.Time        `json:"created_at"`
	Members   []MemberResponse `json:"members,omitempty"`
}

type ListRoomsResponse struct {
	Rooms      []RoomResponse `json:"rooms"`
	NextCursor *uuid.UUID     `json:"next_cursor,omitempty"`
	HasMore    bool           `json:"has_more"`
}

func toRoomResponse(r *Room) RoomResponse {
	members := make([]MemberResponse, 0, len(r.Members))
	for _, m := range r.Members {
		members = append(members, MemberResponse{
			UserID:   m.UserID,
			Role:     m.Role,
			JoinedAt: m.JoinedAt.UTC(),
		})
	}
	return RoomResponse{
		ID:        r.ID,
		Type:      r.Type,
		Name:      r.Name,
		CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt.UTC(),
		Members:   members,
	}
}
