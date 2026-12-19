package room

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/outbox"
	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/redisx"
	"github.com/Chheangseng/chat-system/backend/internal/realtime"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	DefaultPageLimit = 25
	MaxPageLimit     = 100
	roomCacheTTL     = 30 * time.Second
	memberCacheTTL   = 30 * time.Second
)

func ClampLimit(limit int) int {
	if limit <= 0 {
		return DefaultPageLimit
	}
	if limit > MaxPageLimit {
		return MaxPageLimit
	}
	return limit
}

type UserChecker interface {
	Exists(ctx context.Context, id uuid.UUID) (bool, error)
	FindExistingIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]struct{}, error)
}

type InviteCreator interface {
	CreatePendingInTx(ctx context.Context, tx *gorm.DB, roomID, inviterID, inviteeID uuid.UUID) (any, error)
}

type MemberAccess struct {
	Role       MemberRole `json:"role"`
	MutedUntil *time.Time `json:"muted_until,omitempty"`
	Active     bool       `json:"active"`
}

type RoomMeta struct {
	Type       RoomType       `json:"type"`
	Visibility RoomVisibility `json:"visibility"`
	Status     RoomStatus     `json:"status"`
}

type Service struct {
	repo          Repository
	userChecker   UserChecker
	inviteCreator InviteCreator
	notifier      realtime.Notifier
	cache         *redisx.Cache
}

func NewService(repo Repository, userChecker UserChecker, inviteCreator InviteCreator, notifier realtime.Notifier) *Service {
	return &Service{
		repo:          repo,
		userChecker:   userChecker,
		inviteCreator: inviteCreator,
		notifier:      notifier,
	}
}

func (s *Service) WithCache(cache *redisx.Cache) *Service {
	s.cache = cache
	return s
}

func roomMetaCacheKey(roomID uuid.UUID) string {
	return "room:meta:" + roomID.String()
}

func memberCacheKey(roomID, userID uuid.UUID) string {
	return "room:mem:" + roomID.String() + ":" + userID.String()
}

func (s *Service) InvalidateRoomCache(ctx context.Context, roomID uuid.UUID) {
	if s.cache != nil {
		s.cache.Delete(ctx, roomMetaCacheKey(roomID))
	}
}

func (s *Service) InvalidateMemberCache(ctx context.Context, roomID, userID uuid.UUID) {
	if s.cache != nil {
		s.cache.Delete(ctx, memberCacheKey(roomID, userID))
	}
}

func (s *Service) GetRoomMeta(ctx context.Context, roomID uuid.UUID) (*RoomMeta, error) {
	load := func(loadCtx context.Context) (any, error) {
		rm, err := s.repo.FindByID(loadCtx, roomID)
		if err != nil {
			return nil, err
		}
		return RoomMeta{Type: rm.Type, Visibility: rm.Visibility, Status: rm.Status}, nil
	}
	if s.cache == nil {
		v, err := load(ctx)
		if err != nil {
			return nil, err
		}
		meta := v.(RoomMeta)
		return &meta, nil
	}
	var meta RoomMeta
	if err := s.cache.GetOrLoad(ctx, roomMetaCacheKey(roomID), roomCacheTTL, &meta, load); err != nil {
		return nil, err
	}
	return &meta, nil
}

func (s *Service) GetMemberAccess(ctx context.Context, roomID, userID uuid.UUID) (*MemberAccess, error) {
	load := func(loadCtx context.Context) (any, error) {
		m, err := s.repo.FindMember(loadCtx, roomID, userID)
		if err != nil {
			if errors.Is(err, ErrNotRoomMember) {
				return MemberAccess{Active: false}, nil
			}
			return nil, err
		}
		return MemberAccess{
			Role:       m.Role,
			MutedUntil: utcPtr(m.MutedUntil),
			Active:     m.IsActive(),
		}, nil
	}
	if s.cache == nil {
		v, err := load(ctx)
		if err != nil {
			return nil, err
		}
		access := v.(MemberAccess)
		return &access, nil
	}
	var access MemberAccess
	if err := s.cache.GetOrLoad(ctx, memberCacheKey(roomID, userID), memberCacheTTL, &access, load); err != nil {
		return nil, err
	}
	return &access, nil
}

func (s *Service) IsActiveMember(ctx context.Context, roomID, userID uuid.UUID) (bool, error) {
	access, err := s.GetMemberAccess(ctx, roomID, userID)
	if err != nil {
		return false, err
	}
	return access.Active, nil
}

func (s *Service) ListActiveRoomIDsByUser(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return s.repo.ListActiveRoomIDsByUser(ctx, userID)
}

func (s *Service) CreateDirectRoom(ctx context.Context, creatorID, targetUserID uuid.UUID) (*RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if creatorID == targetUserID {
		return nil, CannotChatWithSelf()
	}

	exists, err := s.userChecker.Exists(ctx, targetUserID)
	if err != nil {
		return nil, apperr.Internal("failed to verify target user", fmt.Errorf("check user %s: %w", targetUserID, err))
	}
	if !exists {
		return nil, TargetUserNotFound(fmt.Errorf("user %s: %w", targetUserID, ErrTargetUserNotFound))
	}

	directKey := BuildDirectKey(creatorID, targetUserID)
	if _, err := s.repo.FindDirectByKey(ctx, directKey); err == nil {
		return nil, DirectRoomExists(nil)
	} else if !errors.Is(err, ErrRoomNotFound) {
		return nil, apperr.Internal("failed to check existing direct room", fmt.Errorf("find direct room %s: %w", directKey, err))
	}

	rm := &Room{
		Type:       RoomTypeDirect,
		Visibility: VisibilityPrivate,
		Status:     StatusActive,
		DirectKey:  &directKey,
	}
	rm.CreatedBy = &creatorID
	owner := &RoomMember{
		UserID:   creatorID,
		Role:     RoleOwner,
		JoinedAt: time.Now().UTC(),
	}

	var createdInvite any
	err = s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.repo.CreateRoomWithOwnerTx(ctx, tx, rm, owner); err != nil {
			return err
		}
		if s.inviteCreator != nil {
			inv, err := s.inviteCreator.CreatePendingInTx(ctx, tx, rm.ID, creatorID, targetUserID)
			if err != nil {
				return err
			}
			createdInvite = inv
		}
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "room.created",
			AggregateType: "room",
			AggregateID:   rm.ID,
			RoomID:        &rm.ID,
			ActorID:       &creatorID,
			Payload:       map[string]any{"room_id": rm.ID, "type": rm.Type, "target_user_id": targetUserID},
		})
	})
	if err != nil {
		if apperr.IsUniqueViolation(err) {
			return nil, DirectRoomExists(fmt.Errorf("%w: %w", ErrDirectRoomExists, err))
		}
		return nil, apperr.Internal("failed to create direct room", fmt.Errorf("create direct room (%s, %s): %w", creatorID, targetUserID, err))
	}

	if s.notifier != nil {
		s.notifier.SubscribeUserToRoom(creatorID, rm.ID)
		if createdInvite != nil {
			s.notifier.SendToUser(targetUserID, realtime.NewEvent(realtime.EventInviteReceived, createdInvite))
		}
	}

	resp := toRoomResponse(rm)
	return &resp, nil
}

func (s *Service) CreateGroupRoom(ctx context.Context, creatorID uuid.UUID, req CreateGroupRoomRequest) (*RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, InvalidRoomUpdate("room name cannot be empty")
	}

	visibility := req.Visibility
	if visibility == "" {
		visibility = VisibilityPrivate
	}

	var desc *string
	if req.Description != nil {
		trimmed := strings.TrimSpace(*req.Description)
		if trimmed != "" {
			desc = &trimmed
		}
	}

	// Deduplicate initial invitees and batch-verify existence in ONE query (fixes N+1!).
	seen := make(map[uuid.UUID]struct{}, len(req.InviteeIDs))
	invitees := make([]uuid.UUID, 0, len(req.InviteeIDs))
	for _, id := range req.InviteeIDs {
		if id == uuid.Nil || id == creatorID {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		invitees = append(invitees, id)
	}
	if len(invitees) > 0 {
		found, err := s.userChecker.FindExistingIDs(ctx, invitees)
		if err != nil {
			return nil, apperr.Internal("failed to verify invitees", fmt.Errorf("batch check users: %w", err))
		}
		for _, id := range invitees {
			if _, ok := found[id]; !ok {
				return nil, TargetUserNotFound(fmt.Errorf("user %s: %w", id, ErrTargetUserNotFound))
			}
		}
	}

	rm := &Room{
		Type:        RoomTypeGroup,
		Visibility:  visibility,
		Status:      StatusActive,
		Name:        name,
		Description: desc,
	}
	rm.CreatedBy = &creatorID
	owner := &RoomMember{
		UserID:   creatorID,
		Role:     RoleOwner,
		JoinedAt: time.Now().UTC(),
	}

	type pendingNotification struct {
		inviteeID uuid.UUID
		payload   any
	}
	notifications := make([]pendingNotification, 0, len(invitees))

	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.repo.CreateRoomWithOwnerTx(ctx, tx, rm, owner); err != nil {
			return err
		}
		if s.inviteCreator != nil {
			for _, inviteeID := range invitees {
				inv, err := s.inviteCreator.CreatePendingInTx(ctx, tx, rm.ID, creatorID, inviteeID)
				if err != nil {
					return err
				}
				notifications = append(notifications, pendingNotification{inviteeID: inviteeID, payload: inv})
			}
		}
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "room.created",
			AggregateType: "room",
			AggregateID:   rm.ID,
			RoomID:        &rm.ID,
			ActorID:       &creatorID,
			Payload:       map[string]any{"room_id": rm.ID, "type": rm.Type, "visibility": rm.Visibility, "name": rm.Name},
		})
	})
	if err != nil {
		return nil, apperr.Internal("failed to create group room", fmt.Errorf("create group room by %s: %w", creatorID, err))
	}

	if s.notifier != nil {
		s.notifier.SubscribeUserToRoom(creatorID, rm.ID)
		for _, n := range notifications {
			s.notifier.SendToUser(n.inviteeID, realtime.NewEvent(realtime.EventInviteReceived, n.payload))
		}
	}

	resp := toRoomResponse(rm)
	return &resp, nil
}

func (s *Service) ListMyRooms(ctx context.Context, userID uuid.UUID, search, roomType string, beforeID *uuid.UUID, limit int) (*ListRoomsResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	normalizedType := strings.TrimSpace(strings.ToLower(roomType))
	if normalizedType == "all" {
		normalizedType = ""
	}

	clamped := ClampLimit(limit)
	rows, err := s.repo.ListByUserID(ctx, userID, strings.TrimSpace(search), normalizedType, beforeID, clamped+1)
	if err != nil {
		return nil, apperr.Internal("failed to list rooms", fmt.Errorf("list rooms for user %s: %w", userID, err))
	}

	hasMore := len(rows) > clamped
	if hasMore {
		rows = rows[:clamped]
	}

	out := make([]RoomResponse, 0, len(rows))
	for i := range rows {
		r := toRoomResponse(&rows[i].Room)
		r.UnreadCount = rows[i].UnreadCount
		r.LastMessage = rows[i].LastMessage
		out = append(out, r)
	}

	var nextCursor *uuid.UUID
	if hasMore && len(out) > 0 {
		lastID := out[len(out)-1].ID
		nextCursor = &lastID
	}

	return &ListRoomsResponse{
		Rooms:      out,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *Service) DiscoverPublicRooms(ctx context.Context, search string, beforeID *uuid.UUID, limit int) (*ListRoomsResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	clamped := ClampLimit(limit)
	rooms, counts, err := s.repo.DiscoverPublic(ctx, strings.TrimSpace(search), beforeID, clamped+1)
	if err != nil {
		return nil, apperr.Internal("failed to discover public rooms", fmt.Errorf("discover public rooms: %w", err))
	}
	hasMore := len(rooms) > clamped
	if hasMore {
		rooms = rooms[:clamped]
	}
	out := make([]RoomResponse, 0, len(rooms))
	for i := range rooms {
		r := toRoomResponse(&rooms[i])
		r.MemberCount = counts[rooms[i].ID]
		out = append(out, r)
	}
	var nextCursor *uuid.UUID
	if hasMore && len(out) > 0 {
		lastID := out[len(out)-1].ID
		nextCursor = &lastID
	}
	return &ListRoomsResponse{
		Rooms:      out,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *Service) GetRoom(ctx context.Context, roomID, userID uuid.UUID) (*RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	member, err := s.repo.FindMember(ctx, roomID, userID)
	if err != nil {
		if errors.Is(err, ErrNotRoomMember) {
			return nil, NotRoomMember(fmt.Errorf("room %s user %s: %w", roomID, userID, err))
		}
		return nil, apperr.Internal("failed to verify room membership", fmt.Errorf("find member room %s user %s: %w", roomID, userID, err))
	}

	rm, err := s.repo.FindByIDWithMembers(ctx, roomID)
	if err != nil {
		if errors.Is(err, ErrRoomNotFound) {
			return nil, RoomNotFound(fmt.Errorf("room %s: %w", roomID, err))
		}
		return nil, apperr.Internal("failed to load room", fmt.Errorf("find room %s: %w", roomID, err))
	}
	resp := toRoomResponse(rm)
	unread := rm.LastSeq - member.LastReadSeq
	if unread < 0 {
		unread = 0
	}
	resp.UnreadCount = unread
	lastMsgs, err := s.repo.FindLastMessagesByRoomIDs(ctx, []uuid.UUID{roomID})
	if err != nil {
		return nil, apperr.Internal("failed to load last message", fmt.Errorf("find last message room %s: %w", roomID, err))
	}
	resp.LastMessage = lastMsgs[roomID]
	return &resp, nil
}

// UpdateRoom applies three-state PATCH updates (name, description nullable, visibility).
func (s *Service) UpdateRoom(ctx context.Context, roomID, actorID uuid.UUID, req UpdateRoomRequest) (*RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !req.Name.Set && !req.Description.Set && !req.Visibility.Set {
		return nil, InvalidRoomUpdate("at least one field must be provided")
	}

	rm, err := s.repo.FindByID(ctx, roomID)
	if err != nil {
		if errors.Is(err, ErrRoomNotFound) {
			return nil, RoomNotFound(err)
		}
		return nil, apperr.Internal("failed to load room", err)
	}
	if rm.Status == StatusArchived {
		return nil, RoomArchived()
	}

	actor, err := s.repo.FindMember(ctx, roomID, actorID)
	if err != nil {
		if errors.Is(err, ErrNotRoomMember) {
			return nil, NotRoomMember(err)
		}
		return nil, apperr.Internal("failed to load membership", err)
	}
	if actor.Role.Power() < RoleAdmin.Power() {
		return nil, InsufficientRole("only room owners and admins can update room settings")
	}

	updates := map[string]any{"updated_at": time.Now().UTC()}
	if req.Name.Set {
		if !req.Name.Valid {
			return nil, InvalidRoomUpdate("room name cannot be null")
		}
		name := strings.TrimSpace(req.Name.Value)
		if name == "" || len(name) > 100 {
			return nil, InvalidRoomUpdate("room name must be between 1 and 100 characters")
		}
		updates["name"] = name
	}
	if req.Description.Set {
		if !req.Description.Valid {
			updates["description"] = nil
		} else {
			d := strings.TrimSpace(req.Description.Value)
			if len(d) > 500 {
				return nil, InvalidRoomUpdate("description must be at most 500 characters")
			}
			if d == "" {
				updates["description"] = nil
			} else {
				updates["description"] = d
			}
		}
	}
	if req.Visibility.Set {
		if !req.Visibility.Valid {
			return nil, InvalidRoomUpdate("visibility cannot be null")
		}
		if rm.Type == RoomTypeDirect {
			return nil, InvalidRoomUpdate("direct rooms cannot be public")
		}
		if req.Visibility.Value != VisibilityPrivate && req.Visibility.Value != VisibilityPublic {
			return nil, InvalidRoomUpdate("visibility must be private or public")
		}
		updates["visibility"] = req.Visibility.Value
	}

	if err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.repo.UpdateRoomTx(ctx, tx, roomID, updates); err != nil {
			return err
		}
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "room.updated",
			AggregateType: "room",
			AggregateID:   roomID,
			RoomID:        &roomID,
			ActorID:       &actorID,
			Payload:       updates,
		})
	}); err != nil {
		return nil, apperr.Internal("failed to update room", err)
	}

	s.InvalidateRoomCache(ctx, roomID)
	updated, err := s.repo.FindByIDWithMembers(ctx, roomID)
	if err != nil {
		return nil, apperr.Internal("failed to reload room", err)
	}
	resp := toRoomResponse(updated)
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventRoomUpdated, resp))
	}
	return &resp, nil
}

// UpdateRoomStatus freezes, unfreezes, or archives a room.
func (s *Service) UpdateRoomStatus(ctx context.Context, roomID, actorID uuid.UUID, status RoomStatus) (*RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	rm, err := s.repo.FindByID(ctx, roomID)
	if err != nil {
		if errors.Is(err, ErrRoomNotFound) {
			return nil, RoomNotFound(err)
		}
		return nil, apperr.Internal("failed to load room", err)
	}
	if rm.Status == StatusArchived {
		return nil, RoomArchived()
	}

	actor, err := s.repo.FindMember(ctx, roomID, actorID)
	if err != nil {
		if errors.Is(err, ErrNotRoomMember) {
			return nil, NotRoomMember(err)
		}
		return nil, apperr.Internal("failed to load membership", err)
	}
	if status == StatusArchived && actor.Role != RoleOwner {
		return nil, NotRoomOwner(nil)
	}
	if actor.Role.Power() < RoleAdmin.Power() {
		return nil, InsufficientRole("only room owners and admins can freeze or unfreeze rooms")
	}

	now := time.Now().UTC()
	updates := map[string]any{"status": status, "updated_at": now}
	switch status {
	case StatusFrozen:
		updates["frozen_at"] = now
	case StatusArchived:
		updates["archived_at"] = now
	case StatusActive:
		updates["frozen_at"] = nil
	}

	if err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.repo.UpdateRoomTx(ctx, tx, roomID, updates); err != nil {
			return err
		}
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "room.status_changed",
			AggregateType: "room",
			AggregateID:   roomID,
			RoomID:        &roomID,
			ActorID:       &actorID,
			Payload:       map[string]any{"room_id": roomID, "status": status},
		})
	}); err != nil {
		return nil, apperr.Internal("failed to update room status", err)
	}

	s.InvalidateRoomCache(ctx, roomID)
	updated, err := s.repo.FindByIDWithMembers(ctx, roomID)
	if err != nil {
		return nil, apperr.Internal("failed to reload room", err)
	}
	resp := toRoomResponse(updated)
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventRoomStatusChanged, map[string]any{
			"room_id": roomID,
			"status":  status,
		}))
	}
	return &resp, nil
}

// JoinRoom lets users idempotently join a public group room (rejecting banned users or archived rooms).
func (s *Service) JoinRoom(ctx context.Context, roomID, userID uuid.UUID) (*RoomResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	rm, err := s.repo.FindByID(ctx, roomID)
	if err != nil {
		if errors.Is(err, ErrRoomNotFound) {
			return nil, RoomNotFound(err)
		}
		return nil, apperr.Internal("failed to load room", err)
	}
	if rm.Status == StatusArchived {
		return nil, RoomArchived()
	}
	if rm.Type != RoomTypeGroup || rm.Visibility != VisibilityPublic {
		return nil, RoomPrivate()
	}

	now := time.Now().UTC()
	var newlyJoined bool
	err = s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, joined, err := s.repo.UpsertRejoinMemberTx(ctx, tx, roomID, userID, RoleMember, now)
		if err != nil {
			return err
		}
		newlyJoined = joined
		if joined {
			return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
				EventType:     "member.joined",
				AggregateType: "room_member",
				AggregateID:   userID,
				RoomID:        &roomID,
				ActorID:       &userID,
				Payload:       map[string]any{"room_id": roomID, "user_id": userID},
			})
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrMemberBanned) {
			return nil, MemberBanned()
		}
		return nil, apperr.Internal("failed to join room", err)
	}

	s.InvalidateMemberCache(ctx, roomID, userID)
	if s.notifier != nil {
		s.notifier.SubscribeUserToRoom(userID, roomID)
		if newlyJoined {
			s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventMemberJoined, map[string]any{
				"room_id": roomID,
				"user_id": userID,
			}))
		}
	}

	return s.GetRoom(ctx, roomID, userID)
}

func (s *Service) LeaveRoom(ctx context.Context, roomID, userID uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	var left bool
	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		member, err := s.repo.FindMember(ctx, roomID, userID)
		if err != nil {
			if errors.Is(err, ErrNotRoomMember) {
				// Check if already left — idempotent leave.
				anyMem, err2 := s.repo.FindMemberAny(ctx, roomID, userID)
				if err2 == nil && anyMem.LeftAt != nil {
					return nil
				}
				return ErrNotRoomMember
			}
			return err
		}
		if member.Role == RoleOwner {
			return ErrOwnerCannotLeave
		}
		changed, err := s.repo.SoftLeaveMemberTx(ctx, tx, roomID, userID, time.Now().UTC())
		if err != nil {
			return err
		}
		left = changed
		if changed {
			return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
				EventType:     "member.left",
				AggregateType: "room_member",
				AggregateID:   userID,
				RoomID:        &roomID,
				ActorID:       &userID,
				Payload:       map[string]any{"room_id": roomID, "user_id": userID},
			})
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotRoomMember) {
			return NotRoomMember(err)
		}
		if errors.Is(err, ErrOwnerCannotLeave) {
			return OwnerCannotLeave()
		}
		return apperr.Internal("failed to leave room", err)
	}

	s.InvalidateMemberCache(ctx, roomID, userID)
	if s.notifier != nil {
		s.notifier.UnsubscribeUserFromRoom(userID, roomID)
		if left {
			s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventMemberLeft, map[string]any{
				"room_id": roomID,
				"user_id": userID,
			}))
		}
	}
	return nil
}

func (s *Service) UpdateMemberRole(ctx context.Context, roomID, actorID, targetUserID uuid.UUID, role MemberRole) (*MemberResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !role.IsValid() {
		return nil, InvalidRoomUpdate("invalid role")
	}

	rm, err := s.repo.FindByID(ctx, roomID)
	if err != nil {
		if errors.Is(err, ErrRoomNotFound) {
			return nil, RoomNotFound(err)
		}
		return nil, apperr.Internal("failed to load room", err)
	}
	if rm.Status == StatusArchived {
		return nil, RoomArchived()
	}

	now := time.Now().UTC()
	var updatedMember *RoomMember
	err = s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		actor, err := s.repo.FindMember(ctx, roomID, actorID)
		if err != nil {
			return err
		}
		if actor.Role != RoleOwner {
			return ErrNotRoomOwner
		}
		target, err := s.repo.FindMember(ctx, roomID, targetUserID)
		if err != nil {
			if errors.Is(err, ErrNotRoomMember) {
				return ErrTargetNotRoomMember
			}
			return err
		}

		// Ownership transfer atomically demotes previous owner to admin.
		if role == RoleOwner {
			if actorID != targetUserID {
				if err := s.repo.UpdateMemberTx(ctx, tx, roomID, actorID, map[string]any{"role": RoleAdmin, "updated_at": now}); err != nil {
					return err
				}
			}
		} else if actorID == targetUserID {
			return ErrOwnerCannotLeave
		}

		if err := s.repo.UpdateMemberTx(ctx, tx, roomID, targetUserID, map[string]any{"role": role, "updated_at": now}); err != nil {
			return err
		}
		target.Role = role
		updatedMember = target

		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "member.role_updated",
			AggregateType: "room_member",
			AggregateID:   targetUserID,
			RoomID:        &roomID,
			ActorID:       &actorID,
			Payload:       map[string]any{"room_id": roomID, "user_id": targetUserID, "role": role},
		})
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrNotRoomMember):
			return nil, NotRoomMember(err)
		case errors.Is(err, ErrNotRoomOwner):
			return nil, NotRoomOwner(err)
		case errors.Is(err, ErrTargetNotRoomMember):
			return nil, TargetNotRoomMember(err)
		case errors.Is(err, ErrOwnerCannotLeave):
			return nil, OwnerCannotLeave()
		default:
			return nil, apperr.Internal("failed to update member role", err)
		}
	}

	s.InvalidateMemberCache(ctx, roomID, actorID)
	s.InvalidateMemberCache(ctx, roomID, targetUserID)
	resp := toMemberResponse(updatedMember)
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventMemberRoleUpdated, map[string]any{
			"room_id": roomID,
			"user_id": targetUserID,
			"role":    role,
		}))
	}
	return &resp, nil
}

func (s *Service) MuteMember(ctx context.Context, roomID, actorID, targetUserID uuid.UUID, durationSeconds int) (*MemberResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var mutedUntil *time.Time
	if durationSeconds > 0 {
		t := time.Now().UTC().Add(time.Duration(durationSeconds) * time.Second)
		mutedUntil = &t
	}

	var updated *RoomMember
	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		actor, target, err := s.authorizeModeration(ctx, roomID, actorID, targetUserID)
		if err != nil {
			return err
		}
		_ = actor
		if err := s.repo.UpdateMemberTx(ctx, tx, roomID, targetUserID, map[string]any{
			"muted_until": mutedUntil,
			"updated_at":  time.Now().UTC(),
		}); err != nil {
			return err
		}
		target.MutedUntil = mutedUntil
		updated = target
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "member.muted",
			AggregateType: "room_member",
			AggregateID:   targetUserID,
			RoomID:        &roomID,
			ActorID:       &actorID,
			Payload:       map[string]any{"room_id": roomID, "user_id": targetUserID, "muted_until": mutedUntil},
		})
	})
	if err != nil {
		return nil, mapModerationError(err)
	}

	s.InvalidateMemberCache(ctx, roomID, targetUserID)
	resp := toMemberResponse(updated)
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventMemberMuted, map[string]any{
			"room_id":     roomID,
			"user_id":     targetUserID,
			"muted_until": mutedUntil,
		}))
	}
	return &resp, nil
}

func (s *Service) BanMember(ctx context.Context, roomID, actorID, targetUserID uuid.UUID, reason string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	now := time.Now().UTC()
	var reasonPtr *string
	if trimmed := strings.TrimSpace(reason); trimmed != "" {
		reasonPtr = &trimmed
	}

	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rm, err := s.repo.FindByID(ctx, roomID)
		if err != nil {
			return err
		}
		if rm.Type == RoomTypeDirect {
			return ErrCannotRemoveInDirect
		}
		if rm.Status == StatusArchived {
			return ErrRoomArchived
		}
		if _, _, err := s.authorizeModeration(ctx, roomID, actorID, targetUserID); err != nil {
			return err
		}
		if err := s.repo.UpdateMemberTx(ctx, tx, roomID, targetUserID, map[string]any{
			"banned_at":  now,
			"banned_by":  actorID,
			"ban_reason": reasonPtr,
			"left_at":    now,
			"updated_at": now,
		}); err != nil {
			return err
		}
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "member.banned",
			AggregateType: "room_member",
			AggregateID:   targetUserID,
			RoomID:        &roomID,
			ActorID:       &actorID,
			Payload:       map[string]any{"room_id": roomID, "user_id": targetUserID, "reason": reasonPtr},
		})
	})
	if err != nil {
		return mapModerationError(err)
	}

	s.InvalidateMemberCache(ctx, roomID, targetUserID)
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventMemberBanned, map[string]any{
			"room_id": roomID,
			"user_id": targetUserID,
			"reason":  reasonPtr,
		}))
		s.notifier.UnsubscribeUserFromRoom(targetUserID, roomID)
	}
	return nil
}

func (s *Service) UnbanMember(ctx context.Context, roomID, actorID, targetUserID uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		actor, err := s.repo.FindMember(ctx, roomID, actorID)
		if err != nil {
			return err
		}
		if actor.Role.Power() < RoleAdmin.Power() {
			return ErrInsufficientRole
		}
		if err := s.repo.UpdateMemberTx(ctx, tx, roomID, targetUserID, map[string]any{
			"banned_at":  nil,
			"banned_by":  nil,
			"ban_reason": nil,
			"updated_at": time.Now().UTC(),
		}); err != nil {
			return err
		}
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "member.unbanned",
			AggregateType: "room_member",
			AggregateID:   targetUserID,
			RoomID:        &roomID,
			ActorID:       &actorID,
			Payload:       map[string]any{"room_id": roomID, "user_id": targetUserID},
		})
	})
	if err != nil {
		return mapModerationError(err)
	}
	s.InvalidateMemberCache(ctx, roomID, targetUserID)
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventMemberUnbanned, map[string]any{
			"room_id": roomID,
			"user_id": targetUserID,
		}))
	}
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, roomID, actorID, targetUserID uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rm, err := s.repo.FindByID(ctx, roomID)
		if err != nil {
			return err
		}
		if rm.Type == RoomTypeDirect {
			return ErrCannotRemoveInDirect
		}
		if rm.Status == StatusArchived {
			return ErrRoomArchived
		}
		if _, _, err := s.authorizeModeration(ctx, roomID, actorID, targetUserID); err != nil {
			return err
		}
		changed, err := s.repo.SoftLeaveMemberTx(ctx, tx, roomID, targetUserID, time.Now().UTC())
		if err != nil {
			return err
		}
		if !changed {
			return ErrTargetNotRoomMember
		}
		return outbox.EnqueueTx(ctx, tx, outbox.EnqueueInput{
			EventType:     "member.removed",
			AggregateType: "room_member",
			AggregateID:   targetUserID,
			RoomID:        &roomID,
			ActorID:       &actorID,
			Payload:       map[string]any{"room_id": roomID, "user_id": targetUserID},
		})
	})
	if err != nil {
		return mapModerationError(err)
	}

	s.InvalidateMemberCache(ctx, roomID, targetUserID)
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventMemberRemoved, map[string]any{
			"room_id": roomID,
			"user_id": targetUserID,
		}))
		s.notifier.UnsubscribeUserFromRoom(targetUserID, roomID)
	}
	return nil
}

func (s *Service) MarkDelivered(ctx context.Context, roomID, userID uuid.UUID, seq int64) (*ReceiptResponse, error) {
	if seq <= 0 {
		return nil, InvalidRoomUpdate("seq must be positive")
	}
	m, unread, err := s.repo.AdvanceDeliveredSeq(ctx, roomID, userID, seq)
	if err != nil {
		if errors.Is(err, ErrNotRoomMember) {
			return nil, NotRoomMember(err)
		}
		return nil, apperr.Internal("failed to update delivery receipt", err)
	}
	resp := &ReceiptResponse{
		RoomID:           roomID,
		UserID:           userID,
		LastDeliveredSeq: m.LastDeliveredSeq,
		LastReadSeq:      m.LastReadSeq,
		UnreadCount:      unread,
	}
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventReceiptUpdated, resp))
	}
	return resp, nil
}

func (s *Service) MarkRead(ctx context.Context, roomID, userID uuid.UUID, seq int64) (*ReceiptResponse, error) {
	if seq <= 0 {
		return nil, InvalidRoomUpdate("seq must be positive")
	}
	m, unread, err := s.repo.AdvanceReadSeq(ctx, roomID, userID, seq)
	if err != nil {
		if errors.Is(err, ErrNotRoomMember) {
			return nil, NotRoomMember(err)
		}
		return nil, apperr.Internal("failed to update read receipt", err)
	}
	resp := &ReceiptResponse{
		RoomID:           roomID,
		UserID:           userID,
		LastDeliveredSeq: m.LastDeliveredSeq,
		LastReadSeq:      m.LastReadSeq,
		UnreadCount:      unread,
	}
	if s.notifier != nil {
		s.notifier.SendToRoom(roomID, realtime.NewEvent(realtime.EventReceiptUpdated, resp))
	}
	return resp, nil
}

func (s *Service) UpdateDeliveredFromWS(ctx context.Context, roomID, userID uuid.UUID, seq int64) error {
	_, err := s.MarkDelivered(ctx, roomID, userID, seq)
	return err
}

func (s *Service) UpdateReadFromWS(ctx context.Context, roomID, userID uuid.UUID, seq int64) error {
	_, err := s.MarkRead(ctx, roomID, userID, seq)
	return err
}

func (s *Service) authorizeModeration(ctx context.Context, roomID, actorID, targetUserID uuid.UUID) (*RoomMember, *RoomMember, error) {
	actor, err := s.repo.FindMember(ctx, roomID, actorID)
	if err != nil {
		return nil, nil, err
	}
	if actor.Role.Power() < RoleAdmin.Power() {
		return nil, nil, ErrInsufficientRole
	}
	if actorID == targetUserID {
		return nil, nil, ErrCannotRemoveOwner
	}
	target, err := s.repo.FindMember(ctx, roomID, targetUserID)
	if err != nil {
		if errors.Is(err, ErrNotRoomMember) {
			return nil, nil, ErrTargetNotRoomMember
		}
		return nil, nil, err
	}
	if target.Role == RoleOwner || actor.Role.Power() <= target.Role.Power() {
		return nil, nil, ErrInsufficientRole
	}
	return actor, target, nil
}

func mapModerationError(err error) error {
	switch {
	case errors.Is(err, ErrRoomNotFound):
		return RoomNotFound(err)
	case errors.Is(err, ErrRoomArchived):
		return RoomArchived()
	case errors.Is(err, ErrCannotRemoveInDirect):
		return CannotRemoveInDirect()
	case errors.Is(err, ErrNotRoomMember):
		return NotRoomMember(err)
	case errors.Is(err, ErrTargetNotRoomMember):
		return TargetNotRoomMember(err)
	case errors.Is(err, ErrCannotRemoveOwner):
		return CannotRemoveOwner()
	case errors.Is(err, ErrInsufficientRole):
		return InsufficientRole("cannot moderate a member with equal or higher role")
	default:
		return apperr.Internal("moderation action failed", err)
	}
}
