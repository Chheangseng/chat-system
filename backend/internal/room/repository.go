package room

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/msgdto"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrRoomNotFound         = errors.New("room not found")
	ErrNotRoomMember        = errors.New("user is not a member of this room")
	ErrNotRoomOwner         = errors.New("only the room owner can perform this action")
	ErrInsufficientRole     = errors.New("insufficient room role for this action")
	ErrRoomFrozen           = errors.New("room is frozen and read-only")
	ErrRoomArchived         = errors.New("room is archived and immutable")
	ErrRoomPrivate          = errors.New("cannot join a private room without an invite")
	ErrMemberMuted          = errors.New("you are muted in this room")
	ErrMemberBanned         = errors.New("you are banned from this room")
	ErrDirectRoomExists     = errors.New("direct room already exists between these users")
	ErrCannotChatWithSelf   = errors.New("cannot create a direct room with yourself")
	ErrOwnerCannotLeave     = errors.New("room owner must transfer ownership before leaving")
	ErrCannotRemoveOwner    = errors.New("cannot remove or moderate the room owner")
	ErrCannotRemoveInDirect = errors.New("cannot remove members from a direct room")
	ErrTargetUserNotFound   = errors.New("target user not found")
	ErrTargetNotRoomMember  = errors.New("target user is not a member of this room")
)

type RoomWithUnread struct {
	Room
	MyLastReadSeq int64
	UnreadCount   int64
	LastMessage   *msgdto.MessageResponse
}

type Repository interface {
	DB() *gorm.DB
	CreateRoomWithOwnerTx(ctx context.Context, tx *gorm.DB, r *Room, owner *RoomMember) error
	FindByID(ctx context.Context, roomID uuid.UUID) (*Room, error)
	FindByIDForUpdateTx(ctx context.Context, tx *gorm.DB, roomID uuid.UUID) (*Room, error)
	FindByIDWithMembers(ctx context.Context, roomID uuid.UUID) (*Room, error)
	FindDirectByKey(ctx context.Context, directKey string) (*Room, error)
	UpdateRoomTx(ctx context.Context, tx *gorm.DB, roomID uuid.UUID, updates map[string]any) error
	ListByUserID(ctx context.Context, userID uuid.UUID, search, roomType string, beforeID *uuid.UUID, limit int) ([]RoomWithUnread, error)
	FindLastMessagesByRoomIDs(ctx context.Context, roomIDs []uuid.UUID) (map[uuid.UUID]*msgdto.MessageResponse, error)
	DiscoverPublic(ctx context.Context, search string, beforeID *uuid.UUID, limit int) ([]Room, map[uuid.UUID]int64, error)
	ListActiveRoomIDsByUser(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	FindMember(ctx context.Context, roomID, userID uuid.UUID) (*RoomMember, error)
	FindMemberAny(ctx context.Context, roomID, userID uuid.UUID) (*RoomMember, error)
	IsMember(ctx context.Context, roomID, userID uuid.UUID) (bool, error)
	CountMembers(ctx context.Context, roomID uuid.UUID) (int64, error)
	ListMemberIDs(ctx context.Context, roomID uuid.UUID) ([]uuid.UUID, error)
	AddMemberTx(ctx context.Context, tx *gorm.DB, m *RoomMember) error
	UpsertRejoinMemberTx(ctx context.Context, tx *gorm.DB, roomID, userID uuid.UUID, role MemberRole, now time.Time) (*RoomMember, bool, error)
	RemoveMember(ctx context.Context, roomID, userID uuid.UUID) error
	SoftLeaveMemberTx(ctx context.Context, tx *gorm.DB, roomID, userID uuid.UUID, now time.Time) (bool, error)
	UpdateMemberTx(ctx context.Context, tx *gorm.DB, roomID, userID uuid.UUID, updates map[string]any) error
	AdvanceDeliveredSeq(ctx context.Context, roomID, userID uuid.UUID, seq int64) (*RoomMember, int64, error)
	AdvanceReadSeq(ctx context.Context, roomID, userID uuid.UUID, seq int64) (*RoomMember, int64, error)
}

type GormRepository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) DB() *gorm.DB {
	return r.db
}

func (r *GormRepository) CreateRoomWithOwnerTx(ctx context.Context, tx *gorm.DB, rm *Room, owner *RoomMember) error {
	if rm.Visibility == "" {
		rm.Visibility = VisibilityPrivate
	}
	if rm.Status == "" {
		rm.Status = StatusActive
	}
	if err := tx.WithContext(ctx).Create(rm).Error; err != nil {
		return err
	}
	owner.RoomID = rm.ID
	if err := tx.WithContext(ctx).Create(owner).Error; err != nil {
		return err
	}
	rm.Members = []RoomMember{*owner}
	return nil
}

func (r *GormRepository) FindByID(ctx context.Context, roomID uuid.UUID) (*Room, error) {
	var rm Room
	if err := r.db.WithContext(ctx).First(&rm, "id = ?", roomID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}
	return &rm, nil
}

func (r *GormRepository) FindByIDForUpdateTx(ctx context.Context, tx *gorm.DB, roomID uuid.UUID) (*Room, error) {
	var rm Room
	if err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&rm, "id = ?", roomID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}
	return &rm, nil
}

func (r *GormRepository) FindByIDWithMembers(ctx context.Context, roomID uuid.UUID) (*Room, error) {
	var rm Room
	if err := r.db.WithContext(ctx).
		Preload("Members", "left_at IS NULL AND banned_at IS NULL").
		First(&rm, "id = ?", roomID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}
	return &rm, nil
}

func (r *GormRepository) FindDirectByKey(ctx context.Context, directKey string) (*Room, error) {
	var rm Room
	if err := r.db.WithContext(ctx).
		Where("type = ? AND direct_key = ?", RoomTypeDirect, directKey).
		First(&rm).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}
	return &rm, nil
}

func (r *GormRepository) UpdateRoomTx(ctx context.Context, tx *gorm.DB, roomID uuid.UUID, updates map[string]any) error {
	res := tx.WithContext(ctx).Model(&Room{}).Where("id = ?", roomID).Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrRoomNotFound
	}
	return nil
}

func (r *GormRepository) ListByUserID(ctx context.Context, userID uuid.UUID, search, roomType string, beforeID *uuid.UUID, limit int) ([]RoomWithUnread, error) {
	type roomRow struct {
		Room
		MyLastReadSeq int64 `gorm:"column:my_last_read_seq"`
	}
	var rows []roomRow
	query := r.db.WithContext(ctx).
		Table("rooms").
		Select("rooms.*, room_members.last_read_seq AS my_last_read_seq").
		Joins("JOIN room_members ON room_members.room_id = rooms.id").
		Where("room_members.user_id = ? AND room_members.left_at IS NULL AND room_members.banned_at IS NULL", userID)
	if roomType == string(RoomTypeDirect) || roomType == string(RoomTypeGroup) {
		query = query.Where("rooms.type = ?", roomType)
	}
	if search != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
		pattern := "%" + escaped + "%"
		query = query.Where(
			`(rooms.name ILIKE ? ESCAPE '\' OR (rooms.type = ? AND EXISTS (
				SELECT 1 FROM room_members om
				JOIN users u ON u.id = om.user_id AND u.deleted_at IS NULL
				WHERE om.room_id = rooms.id AND om.user_id <> ?
				  AND om.left_at IS NULL AND om.banned_at IS NULL
				  AND (u.name ILIKE ? ESCAPE '\' OR u.username ILIKE ? ESCAPE '\' OR u.email ILIKE ? ESCAPE '\')
			)))`,
			pattern, RoomTypeDirect, userID, pattern, pattern, pattern,
		)
	}
	if beforeID != nil && *beforeID != uuid.Nil {
		query = query.Where("rooms.id < ?", *beforeID)
	}
	if err := query.Order("rooms.id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}

	// Single batch query for active members (avoids N+1 preload filtering overhead).
	roomIDs := make([]uuid.UUID, len(rows))
	for i := range rows {
		roomIDs[i] = rows[i].ID
	}
	var members []RoomMember
	if err := r.db.WithContext(ctx).
		Where("room_id IN ? AND left_at IS NULL AND banned_at IS NULL", roomIDs).
		Find(&members).Error; err != nil {
		return nil, err
	}
	byRoom := make(map[uuid.UUID][]RoomMember, len(rows))
	for _, m := range members {
		byRoom[m.RoomID] = append(byRoom[m.RoomID], m)
	}

	lastMessages, err := r.FindLastMessagesByRoomIDs(ctx, roomIDs)
	if err != nil {
		return nil, err
	}

	out := make([]RoomWithUnread, len(rows))
	for i := range rows {
		rm := rows[i].Room
		rm.Members = byRoom[rm.ID]
		unread := rm.LastSeq - rows[i].MyLastReadSeq
		if unread < 0 {
			unread = 0
		}
		out[i] = RoomWithUnread{
			Room:          rm,
			MyLastReadSeq: rows[i].MyLastReadSeq,
			UnreadCount:   unread,
			LastMessage:   lastMessages[rm.ID],
		}
	}
	return out, nil
}

// FindLastMessagesByRoomIDs fetches the latest non-deleted message per room in a single batched query.
func (r *GormRepository) FindLastMessagesByRoomIDs(ctx context.Context, roomIDs []uuid.UUID) (map[uuid.UUID]*msgdto.MessageResponse, error) {
	result := make(map[uuid.UUID]*msgdto.MessageResponse, len(roomIDs))
	if len(roomIDs) == 0 {
		return result, nil
	}
	var msgs []msgdto.MessageResponse
	err := r.db.WithContext(ctx).
		Raw(`SELECT DISTINCT ON (room_id)
				id, room_id, sender_id, seq, client_msg_id, kind, content,
				reply_to_id, mention_ids, edited_at, created_at, updated_at
			FROM messages
			WHERE room_id IN ? AND deleted_at IS NULL
			ORDER BY room_id, seq DESC`, roomIDs).
		Scan(&msgs).Error
	if err != nil {
		return nil, err
	}
	for i := range msgs {
		m := msgs[i]
		m.CreatedAt = m.CreatedAt.UTC()
		m.UpdatedAt = m.UpdatedAt.UTC()
		if m.EditedAt != nil {
			t := m.EditedAt.UTC()
			m.EditedAt = &t
		}
		result[m.RoomID] = &m
	}
	return result, nil
}

func (r *GormRepository) DiscoverPublic(ctx context.Context, search string, beforeID *uuid.UUID, limit int) ([]Room, map[uuid.UUID]int64, error) {
	query := r.db.WithContext(ctx).
		Where("type = ? AND visibility = ? AND status <> ?", RoomTypeGroup, VisibilityPublic, StatusArchived)
	if search != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
		pattern := "%" + escaped + "%"
		query = query.Where(`name ILIKE ? ESCAPE '\'`, pattern)
	}
	if beforeID != nil && *beforeID != uuid.Nil {
		query = query.Where("id < ?", *beforeID)
	}
	var rooms []Room
	if err := query.Order("id DESC").Limit(limit).Find(&rooms).Error; err != nil {
		return nil, nil, err
	}
	counts := make(map[uuid.UUID]int64, len(rooms))
	if len(rooms) == 0 {
		return rooms, counts, nil
	}
	ids := make([]uuid.UUID, len(rooms))
	for i := range rooms {
		ids[i] = rooms[i].ID
	}
	type countRow struct {
		RoomID uuid.UUID
		Cnt    int64
	}
	var crows []countRow
	if err := r.db.WithContext(ctx).
		Raw(`SELECT room_id, COUNT(*) AS cnt FROM room_members
		     WHERE room_id IN ? AND left_at IS NULL AND banned_at IS NULL
		     GROUP BY room_id`, ids).
		Scan(&crows).Error; err != nil {
		return nil, nil, err
	}
	for _, c := range crows {
		counts[c.RoomID] = c.Cnt
	}
	return rooms, counts, nil
}

func (r *GormRepository) ListActiveRoomIDsByUser(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.db.WithContext(ctx).Model(&RoomMember{}).
		Where("user_id = ? AND left_at IS NULL AND banned_at IS NULL", userID).
		Pluck("room_id", &ids).Error
	return ids, err
}

func (r *GormRepository) FindMember(ctx context.Context, roomID, userID uuid.UUID) (*RoomMember, error) {
	var m RoomMember
	if err := r.db.WithContext(ctx).
		Where("room_id = ? AND user_id = ? AND left_at IS NULL AND banned_at IS NULL", roomID, userID).
		First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotRoomMember
		}
		return nil, err
	}
	return &m, nil
}

func (r *GormRepository) FindMemberAny(ctx context.Context, roomID, userID uuid.UUID) (*RoomMember, error) {
	var m RoomMember
	if err := r.db.WithContext(ctx).
		Where("room_id = ? AND user_id = ?", roomID, userID).
		First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotRoomMember
		}
		return nil, err
	}
	return &m, nil
}

func (r *GormRepository) IsMember(ctx context.Context, roomID, userID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.WithContext(ctx).
		Raw("SELECT EXISTS(SELECT 1 FROM room_members WHERE room_id = ? AND user_id = ? AND left_at IS NULL AND banned_at IS NULL)", roomID, userID).
		Scan(&exists).Error
	return exists, err
}

func (r *GormRepository) CountMembers(ctx context.Context, roomID uuid.UUID) (int64, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&RoomMember{}).
		Where("room_id = ? AND left_at IS NULL AND banned_at IS NULL", roomID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *GormRepository) ListMemberIDs(ctx context.Context, roomID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	if err := r.db.WithContext(ctx).Model(&RoomMember{}).
		Where("room_id = ? AND left_at IS NULL AND banned_at IS NULL", roomID).
		Pluck("user_id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *GormRepository) AddMemberTx(ctx context.Context, tx *gorm.DB, m *RoomMember) error {
	_, _, err := r.UpsertRejoinMemberTx(ctx, tx, m.RoomID, m.UserID, m.Role, m.JoinedAt)
	return err
}

// UpsertRejoinMemberTx idempotently inserts or reactivates a soft-left membership.
// Banned members return ErrMemberBanned. Returns (member, newlyJoined, err).
func (r *GormRepository) UpsertRejoinMemberTx(ctx context.Context, tx *gorm.DB, roomID, userID uuid.UUID, role MemberRole, now time.Time) (*RoomMember, bool, error) {
	var existing RoomMember
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("room_id = ? AND user_id = ?", roomID, userID).
		First(&existing).Error
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, err
		}
		m := &RoomMember{
			RoomID:   roomID,
			UserID:   userID,
			Role:     role,
			JoinedAt: now,
		}
		if err := tx.WithContext(ctx).Create(m).Error; err != nil {
			return nil, false, err
		}
		return m, true, nil
	}

	if existing.BannedAt != nil {
		return nil, false, ErrMemberBanned
	}
	if existing.LeftAt == nil {
		// Already an active member — idempotent no-op.
		return &existing, false, nil
	}

	if err := tx.WithContext(ctx).Model(&RoomMember{}).
		Where("id = ?", existing.ID).
		Updates(map[string]any{
			"left_at":    nil,
			"role":       role,
			"joined_at":  now,
			"updated_at": now,
		}).Error; err != nil {
		return nil, false, err
	}
	existing.LeftAt = nil
	existing.Role = role
	existing.JoinedAt = now
	return &existing, true, nil
}

func (r *GormRepository) RemoveMember(ctx context.Context, roomID, userID uuid.UUID) error {
	now := time.Now().UTC()
	res := r.db.WithContext(ctx).Model(&RoomMember{}).
		Where("room_id = ? AND user_id = ? AND left_at IS NULL AND banned_at IS NULL", roomID, userID).
		Updates(map[string]any{"left_at": now, "updated_at": now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrTargetNotRoomMember
	}
	return nil
}

func (r *GormRepository) SoftLeaveMemberTx(ctx context.Context, tx *gorm.DB, roomID, userID uuid.UUID, now time.Time) (bool, error) {
	res := tx.WithContext(ctx).Model(&RoomMember{}).
		Where("room_id = ? AND user_id = ? AND left_at IS NULL AND banned_at IS NULL", roomID, userID).
		Updates(map[string]any{"left_at": now, "updated_at": now})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (r *GormRepository) UpdateMemberTx(ctx context.Context, tx *gorm.DB, roomID, userID uuid.UUID, updates map[string]any) error {
	res := tx.WithContext(ctx).Model(&RoomMember{}).
		Where("room_id = ? AND user_id = ?", roomID, userID).
		Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrTargetNotRoomMember
	}
	return nil
}

func (r *GormRepository) AdvanceDeliveredSeq(ctx context.Context, roomID, userID uuid.UUID, seq int64) (*RoomMember, int64, error) {
	return r.advanceCursor(ctx, roomID, userID, seq, false)
}

func (r *GormRepository) AdvanceReadSeq(ctx context.Context, roomID, userID uuid.UUID, seq int64) (*RoomMember, int64, error) {
	return r.advanceCursor(ctx, roomID, userID, seq, true)
}

func (r *GormRepository) advanceCursor(ctx context.Context, roomID, userID uuid.UUID, seq int64, markRead bool) (*RoomMember, int64, error) {
	type row struct {
		LastDeliveredSeq int64
		LastReadSeq      int64
		RoomLastSeq      int64
	}
	var out row
	var sql string
	if markRead {
		sql = `
			UPDATE room_members rm
			SET last_read_seq = GREATEST(rm.last_read_seq, LEAST(?, r.last_seq)),
			    last_delivered_seq = GREATEST(rm.last_delivered_seq, LEAST(?, r.last_seq)),
			    last_read_at = NOW(),
			    updated_at = NOW()
			FROM rooms r
			WHERE rm.room_id = r.id
			  AND rm.room_id = ? AND rm.user_id = ?
			  AND rm.left_at IS NULL AND rm.banned_at IS NULL
			RETURNING rm.last_delivered_seq, rm.last_read_seq, r.last_seq AS room_last_seq`
		if err := r.db.WithContext(ctx).Raw(sql, seq, seq, roomID, userID).Scan(&out).Error; err != nil {
			return nil, 0, err
		}
	} else {
		sql = `
			UPDATE room_members rm
			SET last_delivered_seq = GREATEST(rm.last_delivered_seq, LEAST(?, r.last_seq)),
			    updated_at = NOW()
			FROM rooms r
			WHERE rm.room_id = r.id
			  AND rm.room_id = ? AND rm.user_id = ?
			  AND rm.left_at IS NULL AND rm.banned_at IS NULL
			RETURNING rm.last_delivered_seq, rm.last_read_seq, r.last_seq AS room_last_seq`
		if err := r.db.WithContext(ctx).Raw(sql, seq, roomID, userID).Scan(&out).Error; err != nil {
			return nil, 0, err
		}
	}

	// If RETURNING yielded nothing, verify membership.
	if out.RoomLastSeq == 0 && out.LastReadSeq == 0 && out.LastDeliveredSeq == 0 {
		exists, err := r.IsMember(ctx, roomID, userID)
		if err != nil {
			return nil, 0, err
		}
		if !exists {
			return nil, 0, ErrNotRoomMember
		}
	}

	unread := out.RoomLastSeq - out.LastReadSeq
	if unread < 0 {
		unread = 0
	}
	return &RoomMember{
		RoomID:           roomID,
		UserID:           userID,
		LastDeliveredSeq: out.LastDeliveredSeq,
		LastReadSeq:      out.LastReadSeq,
	}, unread, nil
}
