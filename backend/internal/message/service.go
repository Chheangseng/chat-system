package message

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Chheangseng/chat-system/backend/internal/attachment"
	"github.com/Chheangseng/chat-system/backend/internal/outbox"
	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/realtime"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	DefaultPageLimit = 50
	MaxPageLimit     = 100
	MaxContentLength = 4000
	MaxSyncLimit     = 200
)

type RoomMembershipChecker interface {
	IsMember(ctx context.Context, roomID, userID uuid.UUID) (bool, error)
	ListMemberIDs(ctx context.Context, roomID uuid.UUID) ([]uuid.UUID, error)
}

// RoomAccessProvider is an optional richer interface implemented by room.Service
// with caching, role checks, mute state, and room freeze/archive state.
type RoomAccessProvider interface {
	GetMemberAccess(ctx context.Context, roomID, userID uuid.UUID) (*room.MemberAccess, error)
	GetRoomMeta(ctx context.Context, roomID uuid.UUID) (*room.RoomMeta, error)
}

type SenderNameLoader interface {
	FindDisplayNamesByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

type AttachmentBinder interface {
	AttachToMessageTx(ctx context.Context, tx *gorm.DB, roomID, uploaderID, messageID uuid.UUID, attachmentIDs []uuid.UUID) ([]attachment.AttachmentResponse, error)
	FindByMessageIDs(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID][]attachment.AttachmentResponse, error)
}

type Service struct {
	repo        Repository
	rooms       RoomMembershipChecker
	access      RoomAccessProvider
	users       SenderNameLoader
	attachments AttachmentBinder
	notifier    realtime.Notifier
}

func NewService(repo Repository, rooms RoomMembershipChecker, users SenderNameLoader, notifier realtime.Notifier) *Service {
	return &Service{
		repo:     repo,
		rooms:    rooms,
		users:    users,
		notifier: notifier,
	}
}

func (s *Service) WithRoomAccess(access RoomAccessProvider) *Service {
	s.access = access
	return s
}

func (s *Service) WithAttachments(binder AttachmentBinder) *Service {
	s.attachments = binder
	return s
}

func (s *Service) checkMembership(ctx context.Context, roomID, userID uuid.UUID) (*room.MemberAccess, error) {
	if s.access != nil {
		access, err := s.access.GetMemberAccess(ctx, roomID, userID)
		if err != nil {
			return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("check membership room %s user %s: %w", roomID, userID, err))
		}
		if !access.Active {
			return nil, room.NotRoomMember(fmt.Errorf("room %s user %s: %w", roomID, userID, room.ErrNotRoomMember))
		}
		return access, nil
	}
	isMember, err := s.rooms.IsMember(ctx, roomID, userID)
	if err != nil {
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("check membership room %s user %s: %w", roomID, userID, err))
	}
	if !isMember {
		return nil, room.NotRoomMember(fmt.Errorf("room %s user %s: %w", roomID, userID, room.ErrNotRoomMember))
	}
	return &room.MemberAccess{Role: room.RoleMember, Active: true}, nil
}

func (s *Service) checkRoomWritable(ctx context.Context, roomID uuid.UUID) error {
	if s.access == nil {
		return nil
	}
	meta, err := s.access.GetRoomMeta(ctx, roomID)
	if err != nil {
		if errors.Is(err, room.ErrRoomNotFound) {
			return room.RoomNotFound(err)
		}
		return apperr.Internal("failed to load room state", err)
	}
	switch meta.Status {
	case room.StatusArchived:
		return room.RoomArchived()
	case room.StatusFrozen:
		return room.RoomFrozen()
	}
	return nil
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

func (s *Service) enrichMessages(ctx context.Context, responses []MessageResponse) error {
	if len(responses) == 0 {
		return nil
	}
	if err := s.populateSenderNames(ctx, responses); err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(responses))
	for i := range responses {
		ids[i] = responses[i].ID
	}
	if reactions, err := s.repo.ListReactionsByMessageIDs(ctx, ids); err == nil {
		for i := range responses {
			if r := reactions[responses[i].ID]; len(r) > 0 {
				responses[i].Reactions = r
			}
		}
	}
	if s.attachments != nil {
		if atts, err := s.attachments.FindByMessageIDs(ctx, ids); err == nil {
			for i := range responses {
				if a := atts[responses[i].ID]; len(a) > 0 {
					responses[i].Attachments = a
				}
			}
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

// SendMessage preserves the existing signature for callers and unit tests.
func (s *Service) SendMessage(ctx context.Context, roomID, senderID uuid.UUID, content string) (*MessageResponse, error) {
	return s.SendMessageWithOptions(ctx, roomID, senderID, SendMessageRequest{Content: content})
}

func (s *Service) SendMessageWithOptions(ctx context.Context, roomID, senderID uuid.UUID, req SendMessageRequest) (*MessageResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(req.Content)
	if trimmed == "" && len(req.AttachmentIDs) == 0 {
		return nil, EmptyMessage()
	}
	if utf8.RuneCountInString(trimmed) > MaxContentLength {
		return nil, MessageTooLong()
	}

	clientMsgID := strings.TrimSpace(req.ClientMsgID)
	var clientMsgPtr *string
	if clientMsgID != "" {
		if len(clientMsgID) > 64 {
			clientMsgID = clientMsgID[:64]
		}
		clientMsgPtr = &clientMsgID
	}

	access, err := s.checkMembership(ctx, roomID, senderID)
	if err != nil {
		return nil, err
	}
	if access.MutedUntil != nil && access.MutedUntil.After(time.Now().UTC()) {
		return nil, room.MemberMuted()
	}
	if err := s.checkRoomWritable(ctx, roomID); err != nil {
		return nil, err
	}

	// Fast idempotent retry path before allocating a sequence number.
	if clientMsgPtr != nil {
		if existing, err := s.repo.FindByClientMsgID(ctx, roomID, senderID, *clientMsgPtr); err == nil {
			resps := []MessageResponse{toMessageResponse(existing)}
			_ = s.enrichMessages(ctx, resps)
			resp := resps[0]
			return &resp, nil
		}
	}

	if req.ReplyToID != nil && *req.ReplyToID != uuid.Nil {
		exists, err := s.repo.ExistsActiveInRoom(ctx, roomID, *req.ReplyToID)
		if err != nil {
			return nil, apperr.Internal("failed to validate reply target", err)
		}
		if !exists {
			return nil, InvalidReplyTo()
		}
	}

	msg := &Message{
		RoomID:      roomID,
		SenderID:    senderID,
		ClientMsgID: clientMsgPtr,
		Kind:        KindText,
		Content:     trimmed,
		ReplyToID:   req.ReplyToID,
		MentionIDs:  UUIDList(dedupeUUIDs(req.MentionIDs)),
	}

	var attached []attachment.AttachmentResponse
	db := s.repo.DB()
	if db == nil {
		// Unit-test path with mocked repository.
		if err := s.repo.Create(ctx, msg); err != nil {
			return nil, apperr.Internal("failed to send message", fmt.Errorf("create message room %s sender %s: %w", roomID, senderID, err))
		}
	} else {
		now := time.Now().UTC()
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			seq, status, err := s.repo.NextRoomSeqTx(ctx, tx, roomID, now)
			if err != nil {
				return err
			}
			if status == string(room.StatusArchived) {
				return room.ErrRoomArchived
			}
			if status == string(room.StatusFrozen) {
				return room.ErrRoomFrozen
			}
			msg.Seq = seq
			if err := s.repo.CreateTx(ctx, tx, msg); err != nil {
				return err
			}
			if s.attachments != nil && len(req.AttachmentIDs) > 0 {
				att, err := s.attachments.AttachToMessageTx(ctx, tx, roomID, senderID, msg.ID, req.AttachmentIDs)
				if err != nil {
					return err
				}
				attached = att
			}
			return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
				EventType:     "message.created",
				AggregateType: "message",
				AggregateID:   msg.ID,
				RoomID:        &roomID,
				ActorID:       &senderID,
				Payload: map[string]any{
					"message_id":  msg.ID,
					"room_id":     roomID,
					"sender_id":   senderID,
					"seq":         msg.Seq,
					"mention_ids": msg.MentionIDs,
				},
			})
		})
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, room.RoomNotFound(err)
			}
			if errors.Is(err, room.ErrRoomArchived) {
				return nil, room.RoomArchived()
			}
			if errors.Is(err, room.ErrRoomFrozen) {
				return nil, room.RoomFrozen()
			}
			if apperr.IsUniqueViolation(err) && clientMsgPtr != nil {
				// Concurrent retry won the unique constraint — return the winner idempotently.
				if existing, findErr := s.repo.FindByClientMsgID(ctx, roomID, senderID, *clientMsgPtr); findErr == nil {
					resps := []MessageResponse{toMessageResponse(existing)}
					_ = s.enrichMessages(ctx, resps)
					resp := resps[0]
					return &resp, nil
				}
			}
			return nil, apperr.Internal("failed to send message", fmt.Errorf("create message room %s sender %s: %w", roomID, senderID, err))
		}
	}

	resps := []MessageResponse{toMessageResponse(msg)}
	if err := s.populateSenderNames(ctx, resps); err != nil {
		return nil, err
	}
	resp := resps[0]
	if len(attached) > 0 {
		resp.Attachments = attached
	}

	if s.notifier != nil {
		if s.access != nil {
			// Fast path: room-indexed fan-out + single Redis publish (ZERO ListMemberIDs DB query!).
			s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventMessageCreated, resp))
		} else if memberIDs, err := s.rooms.ListMemberIDs(ctx, roomID); err == nil {
			s.notifier.SendToUsers(memberIDs, realtime.NewEvent(realtime.EventMessageCreated, resp))
		}
		if clientMsgPtr != nil {
			s.notifier.SendToUser(senderID, realtime.NewEvent(realtime.EventMessageAcked, map[string]any{
				"client_msg_id": *clientMsgPtr,
				"message_id":    resp.ID,
				"room_id":       roomID,
				"seq":           resp.Seq,
			}))
		}
	}

	return &resp, nil
}

// SendFromWS implements realtime.MessageSender so WebSocket and REST share the exact same domain flow.
func (s *Service) SendFromWS(ctx context.Context, senderID uuid.UUID, payload realtime.SendMessagePayload) error {
	_, err := s.SendMessageWithOptions(ctx, payload.RoomID, senderID, SendMessageRequest{
		Content:       payload.Content,
		ClientMsgID:   payload.ClientMsgID,
		ReplyToID:     payload.ReplyToID,
		MentionIDs:    payload.MentionIDs,
		AttachmentIDs: payload.AttachmentIDs,
	})
	return err
}

func (s *Service) ListMessages(ctx context.Context, roomID, userID uuid.UUID, search string, beforeID *uuid.UUID, limit int) (*ListMessagesResponse, error) {
	return s.ListMessagesWithSeq(ctx, roomID, userID, search, beforeID, 0, limit)
}

func (s *Service) ListMessagesWithSeq(ctx context.Context, roomID, userID uuid.UUID, search string, beforeID *uuid.UUID, beforeSeq int64, limit int) (*ListMessagesResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if _, err := s.checkMembership(ctx, roomID, userID); err != nil {
		return nil, err
	}

	clamped := ClampLimit(limit)
	var (
		msgs []Message
		err  error
	)
	if beforeSeq > 0 {
		msgs, err = s.repo.ListByRoomSeqCursor(ctx, roomID, strings.TrimSpace(search), beforeSeq, clamped+1)
	} else {
		msgs, err = s.repo.ListByRoomCursor(ctx, roomID, strings.TrimSpace(search), beforeID, clamped+1)
	}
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
	if err := s.enrichMessages(ctx, out); err != nil {
		return nil, err
	}

	var nextCursor *uuid.UUID
	var nextBeforeSeq *int64
	if hasMore && len(out) > 0 {
		lastID := out[len(out)-1].ID
		nextCursor = &lastID
		if out[len(out)-1].Seq > 0 {
			ls := out[len(out)-1].Seq
			nextBeforeSeq = &ls
		}
	}

	return &ListMessagesResponse{
		Messages:      out,
		NextCursor:    nextCursor,
		NextBeforeSeq: nextBeforeSeq,
		HasMore:       hasMore,
	}, nil
}

// SyncSinceSeq returns missed messages strictly after lastSeenSeq for reconnection catch-up.
func (s *Service) SyncSinceSeq(ctx context.Context, roomID, userID uuid.UUID, lastSeenSeq int64, limit int) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := s.checkMembership(ctx, roomID, userID); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > MaxSyncLimit {
		limit = 100
	}
	msgs, latestSeq, err := s.repo.ListSinceSeq(ctx, roomID, lastSeenSeq, limit+1)
	if err != nil {
		return nil, apperr.Internal("failed to sync messages", err)
	}
	hasMore := len(msgs) > limit
	if hasMore {
		msgs = msgs[:limit]
	}
	out := make([]MessageResponse, 0, len(msgs))
	for i := range msgs {
		out = append(out, toMessageResponse(&msgs[i]))
	}
	if err := s.enrichMessages(ctx, out); err != nil {
		return nil, err
	}
	return &SyncMessagesResponse{
		RoomID:    roomID,
		Messages:  out,
		LatestSeq: latestSeq,
		HasMore:   hasMore,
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

	if _, err := s.checkMembership(ctx, roomID, actorID); err != nil {
		return nil, err
	}
	if err := s.checkRoomWritable(ctx, roomID); err != nil {
		return nil, err
	}

	var updated *Message
	var err error
	if s.repo.DB() != nil {
		updated, err = s.repo.UpdateContentBySender(ctx, roomID, messageID, actorID, trimmed)
		if err != nil {
			if errors.Is(err, ErrMessageNotFound) {
				return nil, MessageNotFound(fmt.Errorf("room %s message %s: %w", roomID, messageID, err))
			}
			if errors.Is(err, ErrNotMessageSender) {
				return nil, NotMessageSender()
			}
			return nil, apperr.Internal("failed to update message", fmt.Errorf("update message %s: %w", messageID, err))
		}
	} else {
		msg, findErr := s.repo.FindByID(ctx, roomID, messageID)
		if findErr != nil {
			if errors.Is(findErr, ErrMessageNotFound) {
				return nil, MessageNotFound(fmt.Errorf("room %s message %s: %w", roomID, messageID, findErr))
			}
			return nil, apperr.Internal("failed to load message", fmt.Errorf("find message %s: %w", messageID, findErr))
		}
		if msg.SenderID != actorID {
			return nil, NotMessageSender()
		}
		updated, err = s.repo.UpdateContent(ctx, roomID, messageID, trimmed)
		if err != nil {
			return nil, apperr.Internal("failed to update message", fmt.Errorf("update message %s: %w", messageID, err))
		}
	}

	resps := []MessageResponse{toMessageResponse(updated)}
	if err := s.enrichMessages(ctx, resps); err != nil {
		return nil, err
	}
	resp := resps[0]
	if s.notifier != nil {
		if s.access != nil {
			s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventMessageUpdated, resp))
		} else if memberIDs, err := s.rooms.ListMemberIDs(ctx, roomID); err == nil {
			s.notifier.SendToUsers(memberIDs, realtime.NewEvent(realtime.EventMessageUpdated, resp))
		}
	}
	return &resp, nil
}

func (s *Service) DeleteMessage(ctx context.Context, roomID, messageID, actorID uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	actorAccess, err := s.checkMembership(ctx, roomID, actorID)
	if err != nil {
		return err
	}
	if err := s.checkRoomWritable(ctx, roomID); err != nil {
		return err
	}

	msg, err := s.repo.FindByID(ctx, roomID, messageID)
	if err != nil {
		if errors.Is(err, ErrMessageNotFound) {
			return MessageNotFound(fmt.Errorf("room %s message %s: %w", roomID, messageID, err))
		}
		return apperr.Internal("failed to load message", fmt.Errorf("find message %s: %w", messageID, err))
	}

	// Sender can always delete own message; owner/admin can moderate strictly lower-role messages.
	if msg.SenderID != actorID {
		if actorAccess.Role.Power() < room.RoleAdmin.Power() {
			return CannotDeleteMessage()
		}
		if s.access != nil {
			if senderAccess, err := s.access.GetMemberAccess(ctx, roomID, msg.SenderID); err == nil && senderAccess.Active {
				if actorAccess.Role.Power() <= senderAccess.Role.Power() {
					return CannotDeleteMessage()
				}
			}
		}
	}

	if db := s.repo.DB(); db != nil {
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := s.repo.SoftDeleteTx(ctx, tx, roomID, messageID, actorID); err != nil {
				return err
			}
			return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
				EventType:     "message.deleted",
				AggregateType: "message",
				AggregateID:   messageID,
				RoomID:        &roomID,
				ActorID:       &actorID,
				Payload:       map[string]any{"room_id": roomID, "message_id": messageID, "sender_id": msg.SenderID},
			})
		})
	} else {
		err = s.repo.SoftDelete(ctx, roomID, messageID)
	}
	if err != nil {
		if errors.Is(err, ErrMessageNotFound) {
			return MessageNotFound(fmt.Errorf("room %s message %s: %w", roomID, messageID, err))
		}
		return apperr.Internal("failed to delete message", fmt.Errorf("delete message %s: %w", messageID, err))
	}

	if s.notifier != nil {
		evt := realtime.NewEvent(realtime.EventMessageDeleted, map[string]any{
			"room_id":    roomID,
			"message_id": messageID,
		})
		if s.access != nil {
			s.notifier.SendToRoom(roomID, evt)
		} else if memberIDs, err := s.rooms.ListMemberIDs(ctx, roomID); err == nil {
			s.notifier.SendToUsers(memberIDs, evt)
		}
	}
	return nil
}

func (s *Service) AddReaction(ctx context.Context, roomID, messageID, userID uuid.UUID, req ReactionRequest) ([]ReactionSummary, error) {
	emoji := strings.TrimSpace(req.Emoji)
	if emoji == "" || utf8.RuneCountInString(emoji) > 32 {
		return nil, InvalidEmoji()
	}
	if _, err := s.checkMembership(ctx, roomID, userID); err != nil {
		return nil, err
	}
	if err := s.checkRoomWritable(ctx, roomID); err != nil {
		return nil, err
	}
	exists, err := s.repo.ExistsActiveInRoom(ctx, roomID, messageID)
	if err != nil {
		return nil, apperr.Internal("failed to check message", err)
	}
	if !exists {
		return nil, MessageNotFound(nil)
	}
	var keyPtr *string
	if ck := strings.TrimSpace(req.ClientKey); ck != "" {
		keyPtr = &ck
	}
	if err := s.repo.UpsertReaction(ctx, &Reaction{
		MessageID: messageID,
		RoomID:    roomID,
		UserID:    userID,
		Emoji:     emoji,
		ClientKey: keyPtr,
	}); err != nil {
		return nil, apperr.Internal("failed to add reaction", err)
	}
	grouped, err := s.repo.ListReactionsByMessageIDs(ctx, []uuid.UUID{messageID})
	if err != nil {
		return nil, apperr.Internal("failed to load reactions", err)
	}
	summary := grouped[messageID]
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventReactionUpdated, map[string]any{
			"room_id":    roomID,
			"message_id": messageID,
			"reactions":  summary,
		}))
	}
	return summary, nil
}

func (s *Service) RemoveReaction(ctx context.Context, roomID, messageID, userID uuid.UUID, emoji string) ([]ReactionSummary, error) {
	emoji = strings.TrimSpace(emoji)
	if emoji == "" || utf8.RuneCountInString(emoji) > 32 {
		return nil, InvalidEmoji()
	}
	if _, err := s.checkMembership(ctx, roomID, userID); err != nil {
		return nil, err
	}
	if err := s.checkRoomWritable(ctx, roomID); err != nil {
		return nil, err
	}
	if err := s.repo.DeleteReaction(ctx, roomID, messageID, userID, emoji); err != nil {
		return nil, apperr.Internal("failed to remove reaction", err)
	}
	grouped, err := s.repo.ListReactionsByMessageIDs(ctx, []uuid.UUID{messageID})
	if err != nil {
		return nil, apperr.Internal("failed to load reactions", err)
	}
	summary := grouped[messageID]
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventReactionUpdated, map[string]any{
			"room_id":    roomID,
			"message_id": messageID,
			"reactions":  summary,
		}))
	}
	return summary, nil
}

func dedupeUUIDs(ids []uuid.UUID) []uuid.UUID {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
