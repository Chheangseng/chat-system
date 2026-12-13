package message

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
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

type SenderNameLoader interface {
	FindDisplayNamesByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

type Service struct {
	repo     Repository
	rooms    RoomMembershipChecker
	users    SenderNameLoader
	notifier realtime.Notifier
}

func NewService(repo Repository, rooms RoomMembershipChecker, users SenderNameLoader, notifier realtime.Notifier) *Service {
	return &Service{
		repo:     repo,
		rooms:    rooms,
		users:    users,
		notifier: notifier,
	}
}

func (s *Service) populateSenderNames(ctx context.Context, responses []MessageResponse) error {
	if s.users == nil || len(responses) == 0 {
		return nil
	}

	seen := make(map[uuid.UUID]struct{}, len(responses))
	ids := make([]uuid.UUID, 0, len(responses))
	for i := range responses {
		id := responses[i].SenderID
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}

	names, err := s.users.FindDisplayNamesByIDs(ctx, ids)
	if err != nil {
		return apperr.Internal("failed to load sender names", fmt.Errorf("load sender names: %w", err))
	}

	for i := range responses {
		if name, ok := names[responses[i].SenderID]; ok && name != "" {
			responses[i].SenderName = name
		} else {
			responses[i].SenderName = "Unknown"
		}
	}
	return nil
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, EmptyMessage()
	}
	if utf8.RuneCountInString(trimmed) > MaxContentLength {
		return nil, MessageTooLong()
	}

	isMember, err := s.rooms.IsMember(ctx, roomID, senderID)
	if err != nil {
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("check membership room %s user %s: %w", roomID, senderID, err))
	}
	if !isMember {
		return nil, room.NotRoomMember(fmt.Errorf("room %s user %s: %w", roomID, senderID, room.ErrNotRoomMember))
	}

	msg := &Message{
		RoomID:   roomID,
		SenderID: senderID,
		Content:  trimmed,
	}
	if err := s.repo.Create(ctx, msg); err != nil {
		return nil, apperr.Internal("failed to send message", fmt.Errorf("create message room %s sender %s: %w", roomID, senderID, err))
	}

	resps := []MessageResponse{toMessageResponse(msg)}
	if err := s.populateSenderNames(ctx, resps); err != nil {
		return nil, err
	}
	resp := resps[0]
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

func (s *Service) ListMessages(ctx context.Context, roomID, userID uuid.UUID, search string, beforeID *uuid.UUID, limit int) (*ListMessagesResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	isMember, err := s.rooms.IsMember(ctx, roomID, userID)
	if err != nil {
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("check membership room %s user %s: %w", roomID, userID, err))
	}
	if !isMember {
		return nil, room.NotRoomMember(fmt.Errorf("room %s user %s: %w", roomID, userID, room.ErrNotRoomMember))
	}

	clamped := ClampLimit(limit)
	msgs, err := s.repo.ListByRoomCursor(ctx, roomID, strings.TrimSpace(search), beforeID, clamped+1)
	if err != nil {
		return nil, apperr.Internal("failed to list messages", fmt.Errorf("list messages room %s: %w", roomID, err))
	}

	hasMore := len(msgs) > clamped
	if hasMore {
		msgs = msgs[:clamped]
	}

	out := make([]MessageResponse, 0, len(msgs))
	for i := range msgs {
		out = append(out, toMessageResponse(&msgs[i]))
	}
	if err := s.populateSenderNames(ctx, out); err != nil {
		return nil, err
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

func (s *Service) UpdateMessage(ctx context.Context, roomID, messageID, actorID uuid.UUID, content string) (*MessageResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, EmptyMessage()
	}
	if utf8.RuneCountInString(trimmed) > MaxContentLength {
		return nil, MessageTooLong()
	}

	isMember, err := s.rooms.IsMember(ctx, roomID, actorID)
	if err != nil {
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("check membership room %s user %s: %w", roomID, actorID, err))
	}
	if !isMember {
		return nil, room.NotRoomMember(fmt.Errorf("room %s user %s: %w", roomID, actorID, room.ErrNotRoomMember))
	}

	msg, err := s.repo.FindByID(ctx, roomID, messageID)
	if err != nil {
		if errors.Is(err, ErrMessageNotFound) {
			return nil, MessageNotFound(fmt.Errorf("room %s message %s: %w", roomID, messageID, err))
		}
		return nil, apperr.Internal("failed to load message", fmt.Errorf("find message %s: %w", messageID, err))
	}
	if msg.SenderID != actorID {
		return nil, NotMessageSender()
	}

	updated, err := s.repo.UpdateContent(ctx, roomID, messageID, trimmed)
	if err != nil {
		if errors.Is(err, ErrMessageNotFound) {
			return nil, MessageNotFound(fmt.Errorf("room %s message %s: %w", roomID, messageID, err))
		}
		return nil, apperr.Internal("failed to update message", fmt.Errorf("update message %s: %w", messageID, err))
	}

	resps := []MessageResponse{toMessageResponse(updated)}
	if err := s.populateSenderNames(ctx, resps); err != nil {
		return nil, err
	}
	resp := resps[0]
	if s.notifier != nil {
		if memberIDs, err := s.rooms.ListMemberIDs(ctx, roomID); err == nil {
			s.notifier.SendToUsers(memberIDs, realtime.NewEvent(realtime.EventMessageUpdated, resp))
		}
	}
	return &resp, nil
}

func (s *Service) DeleteMessage(ctx context.Context, roomID, messageID, actorID uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	isMember, err := s.rooms.IsMember(ctx, roomID, actorID)
	if err != nil {
		return apperr.Internal("failed to verify room membership", fmt.Errorf("check membership room %s user %s: %w", roomID, actorID, err))
	}
	if !isMember {
		return room.NotRoomMember(fmt.Errorf("room %s user %s: %w", roomID, actorID, room.ErrNotRoomMember))
	}

	msg, err := s.repo.FindByID(ctx, roomID, messageID)
	if err != nil {
		if errors.Is(err, ErrMessageNotFound) {
			return MessageNotFound(fmt.Errorf("room %s message %s: %w", roomID, messageID, err))
		}
		return apperr.Internal("failed to load message", fmt.Errorf("find message %s: %w", messageID, err))
	}
	if msg.SenderID != actorID {
		return NotMessageSender()
	}

	if err := s.repo.SoftDelete(ctx, roomID, messageID); err != nil {
		if errors.Is(err, ErrMessageNotFound) {
			return MessageNotFound(fmt.Errorf("room %s message %s: %w", roomID, messageID, err))
		}
		return apperr.Internal("failed to delete message", fmt.Errorf("delete message %s: %w", messageID, err))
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
