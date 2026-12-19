package room

import (
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/Chheangseng/chat-system/backend/internal/platform/msgdto"
	"github.com/Chheangseng/chat-system/backend/internal/platform/optional"
	"github.com/google/uuid"
)

type ListRoomsQuery struct {
	httpx.CursorQuery
	Q    string `form:"q" binding:"omitempty,max=100"`
	Type string `form:"type" binding:"omitempty,oneof=all direct group"`
}

type DiscoverRoomsQuery struct {
	httpx.CursorQuery
	Q string `form:"q" binding:"omitempty,max=100"`
}

type CreateDirectRoomRequest struct {
	TargetUserID uuid.UUID `json:"target_user_id" binding:"required"`
}

type CreateGroupRoomRequest struct {
	Name        string         `json:"name" binding:"required,min=1,max=100"`
	Description *string        `json:"description" binding:"omitempty,max=500"`
	Visibility  RoomVisibility `json:"visibility" binding:"omitempty,oneof=private public"`
	InviteeIDs  []uuid.UUID    `json:"invitee_ids" binding:"omitempty,max=50"`
}

// UpdateRoomRequest enforces three-state PATCH semantics on room metadata.
type UpdateRoomRequest struct {
	Name        optional.Field[string]         `json:"name"`
	Description optional.Field[string]         `json:"description"`
	Visibility  optional.Field[RoomVisibility] `json:"visibility"`
}

type UpdateRoomStatusRequest struct {
	Status RoomStatus `json:"status" binding:"required,oneof=active frozen archived"`
}

type UpdateMemberRoleRequest struct {
	Role MemberRole `json:"role" binding:"required,oneof=owner admin member"`
}

type MuteMemberRequest struct {
	DurationSeconds int `json:"duration_seconds" binding:"required,min=0,max=2592000"`
}

type BanMemberRequest struct {
	Reason string `json:"reason" binding:"omitempty,max=255"`
}

type UpdateReceiptRequest struct {
	Seq int64 `json:"seq" binding:"required,min=1"`
}

type MemberResponse struct {
	UserID           uuid.UUID  `json:"user_id"`
	Role             MemberRole `json:"role"`
	JoinedAt         time.Time  `json:"joined_at"`
	MutedUntil       *time.Time `json:"muted_until,omitempty"`
	BannedAt         *time.Time `json:"banned_at,omitempty"`
	LastDeliveredSeq int64      `json:"last_delivered_seq"`
	LastReadSeq      int64      `json:"last_read_seq"`
	LastReadAt       *time.Time `json:"last_read_at,omitempty"`
}

type RoomResponse struct {
	ID            uuid.UUID        `json:"id"`
	Type          RoomType         `json:"type"`
	Visibility    RoomVisibility   `json:"visibility"`
	Status        RoomStatus       `json:"status"`
	Name          string           `json:"name,omitempty"`
	Description   *string          `json:"description,omitempty"`
	LastSeq       int64                   `json:"last_seq"`
	LastMessageAt *time.Time              `json:"last_message_at,omitempty"`
	LastMessage   *msgdto.MessageResponse `json:"last_message,omitempty"`
	UnreadCount   int64                   `json:"unread_count"`
	MemberCount   int64            `json:"member_count,omitempty"`
	CreatedBy     *uuid.UUID       `json:"created_by,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	FrozenAt      *time.Time       `json:"frozen_at,omitempty"`
	ArchivedAt    *time.Time       `json:"archived_at,omitempty"`
	Members       []MemberResponse `json:"members,omitempty"`
}

type ListRoomsResponse struct {
	Rooms      []RoomResponse `json:"rooms"`
	NextCursor *uuid.UUID     `json:"next_cursor,omitempty"`
	HasMore    bool           `json:"has_more"`
}

type ReceiptResponse struct {
	RoomID           uuid.UUID `json:"room_id"`
	UserID           uuid.UUID `json:"user_id"`
	LastDeliveredSeq int64     `json:"last_delivered_seq"`
	LastReadSeq      int64     `json:"last_read_seq"`
	UnreadCount      int64     `json:"unread_count"`
}

func toMemberResponse(m *RoomMember) MemberResponse {
	return MemberResponse{
		UserID:           m.UserID,
		Role:             m.Role,
		JoinedAt:         m.JoinedAt.UTC(),
		MutedUntil:       utcPtr(m.MutedUntil),
		BannedAt:         utcPtr(m.BannedAt),
		LastDeliveredSeq: m.LastDeliveredSeq,
		LastReadSeq:      m.LastReadSeq,
		LastReadAt:       utcPtr(m.LastReadAt),
	}
}

func toRoomResponse(r *Room) RoomResponse {
	members := make([]MemberResponse, 0, len(r.Members))
	for i := range r.Members {
		if r.Members[i].IsActive() {
			members = append(members, toMemberResponse(&r.Members[i]))
		}
	}
	return RoomResponse{
		ID:            r.ID,
		Type:          r.Type,
		Visibility:    r.Visibility,
		Status:        r.Status,
		Name:          r.Name,
		Description:   r.Description,
		LastSeq:       r.LastSeq,
		LastMessageAt: utcPtr(r.LastMessageAt),
		CreatedBy:     r.CreatedBy,
		CreatedAt:     r.CreatedAt.UTC(),
		FrozenAt:      utcPtr(r.FrozenAt),
		ArchivedAt:    utcPtr(r.ArchivedAt),
		Members:       members,
	}
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
