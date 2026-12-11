package message

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/Chheangseng/chat-system/backend/internal/realtime"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/google/uuid"
)

const (
	DefaultPageLimit = 50
	MaxPageLimit     = 100
	MaxContentLength = 4000
)

type RoomMembershipChecker interface {
	IsMember(ctx context.Context, roomID, userID uuid.UUID) (bool, error)
	ListMemberIDs(ctx context.Context, roomID uuid.UUID) ([]uuid.UUID, error)
}

type Service struct {
	repo     Repository
	rooms    RoomMembershipChecker
	notifier realtime.Notifier
}

func NewService(repo Repository, rooms RoomMembershipChecker, notifier realtime.Notifier) *Service {
	return &Service{
		repo:     repo,
		rooms:    rooms,
		notifier: notifier,
	}
}

func ClampLimit(limit int) int {
	if limit <= 0 {
		return DefaultPageLimit
	}
	if limit > MaxPageLimit {
		return MaxPageLimit
	}
	return limit
}

func (s *Service) SendMessage(ctx context.Context, roomID, senderID uuid.UUID, content string) (*MessageResponse, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, ErrEmptyMessage
	}
	if utf8.RuneCountInString(trimmed) > MaxContentLength {
		return nil, ErrMessageTooLong
	}

	isMember, err := s.rooms.IsMember(ctx, roomID, senderID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, room.ErrNotRoomMember
	}

	msg := &Message{
		RoomID:   roomID,
		SenderID: senderID,
		Content:  trimmed,
	}
	if err := s.repo.Create(ctx, msg); err != nil {
		return nil, err
	}

	resp := toMessageResponse(msg)
	if s.notifier != nil {
		if memberIDs, err := s.rooms.ListMemberIDs(ctx, roomID); err == nil {
			s.notifier.SendToUsers(memberIDs, realtime.NewEvent(realtime.EventMessageCreated, resp))
		}
	}

	return &resp, nil
}

// SendFromWS implements realtime.MessageSender so WebSocket and REST share the exact same domain flow.
func (s *Service) SendFromWS(ctx context.Context, roomID, senderID uuid.UUID, content string) error {
	_, err := s.SendMessage(ctx, roomID, senderID, content)
	return err
}

func (s *Service) ListMessages(ctx context.Context, roomID, userID uuid.UUID, beforeID *uuid.UUID, limit int) (*ListMessagesResponse, error) {
	isMember, err := s.rooms.IsMember(ctx, roomID, userID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, room.ErrNotRoomMember
	}

	clamped := ClampLimit(limit)
	msgs, err := s.repo.ListByRoomCursor(ctx, roomID, beforeID, clamped+1)
	if err != nil {
		return nil, err
	}

	hasMore := len(msgs) > clamped
	if hasMore {
		msgs = msgs[:clamped]
	}

	out := make([]MessageResponse, 0, len(msgs))
	for i := range msgs {
		out = append(out, toMessageResponse(&msgs[i]))
	}

	var nextCursor *uuid.UUID
	if hasMore && len(out) > 0 {
		lastID := out[len(out)-1].ID
		nextCursor = &lastID
	}

	return &ListMessagesResponse{
		Messages:   out,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *Service) DeleteMessage(ctx context.Context, roomID, messageID, actorID uuid.UUID) error {
	isMember, err := s.rooms.IsMember(ctx, roomID, actorID)
	if err != nil {
		return err
	}
	if !isMember {
		return room.ErrNotRoomMember
	}

	msg, err := s.repo.FindByID(ctx, roomID, messageID)
	if err != nil {
		return err
	}
	if msg.SenderID != actorID {
		return ErrNotMessageSender
	}

	if err := s.repo.SoftDelete(ctx, roomID, messageID); err != nil {
		return err
	}

	if s.notifier != nil {
		if memberIDs, err := s.rooms.ListMemberIDs(ctx, roomID); err == nil {
			s.notifier.SendToUsers(memberIDs, realtime.NewEvent(realtime.EventMessageDeleted, map[string]any{
				"room_id":    roomID,
				"message_id": messageID,
			}))
		}
	}
	return nil
}
