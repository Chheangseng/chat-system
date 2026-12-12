package room

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrRoomNotFound          = errors.New("room not found")
	ErrNotRoomMember         = errors.New("user is not a member of this room")
	ErrNotRoomOwner          = errors.New("only the room owner can perform this action")
	ErrDirectRoomExists      = errors.New("direct room already exists between these users")
	ErrCannotChatWithSelf    = errors.New("cannot create a direct room with yourself")
	ErrOwnerCannotLeave      = errors.New("room owner cannot leave the room")
	ErrCannotRemoveOwner     = errors.New("cannot remove the room owner")
	ErrCannotRemoveInDirect  = errors.New("cannot remove members from a direct room")
	ErrTargetUserNotFound    = errors.New("target user not found")
	ErrTargetNotRoomMember   = errors.New("target user is not a member of this room")
)

type Repository interface {
	DB() *gorm.DB
	CreateRoomWithOwnerTx(ctx context.Context, tx *gorm.DB, r *Room, owner *RoomMember) error
	FindByID(ctx context.Context, roomID uuid.UUID) (*Room, error)
	FindByIDWithMembers(ctx context.Context, roomID uuid.UUID) (*Room, error)
	FindDirectByKey(ctx context.Context, directKey string) (*Room, error)
	ListByUserID(ctx context.Context, userID uuid.UUID, search, roomType string, beforeID *uuid.UUID, limit int) ([]Room, error)
	FindMember(ctx context.Context, roomID, userID uuid.UUID) (*RoomMember, error)
	IsMember(ctx context.Context, roomID, userID uuid.UUID) (bool, error)
	CountMembers(ctx context.Context, roomID uuid.UUID) (int64, error)
	ListMemberIDs(ctx context.Context, roomID uuid.UUID) ([]uuid.UUID, error)
	AddMemberTx(ctx context.Context, tx *gorm.DB, m *RoomMember) error
	RemoveMember(ctx context.Context, roomID, userID uuid.UUID) error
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

func (r *GormRepository) FindByIDWithMembers(ctx context.Context, roomID uuid.UUID) (*Room, error) {
	var rm Room
	if err := r.db.WithContext(ctx).Preload("Members").First(&rm, "id = ?", roomID).Error; err != nil {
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

func (r *GormRepository) ListByUserID(ctx context.Context, userID uuid.UUID, search, roomType string, beforeID *uuid.UUID, limit int) ([]Room, error) {
	var rooms []Room
	query := r.db.WithContext(ctx).
		Joins("JOIN room_members ON room_members.room_id = rooms.id").
		Where("room_members.user_id = ?", userID)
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
				  AND (u.name ILIKE ? ESCAPE '\' OR u.username ILIKE ? ESCAPE '\' OR u.email ILIKE ? ESCAPE '\')
			)))`,
			pattern, RoomTypeDirect, userID, pattern, pattern, pattern,
		)
	}
	if beforeID != nil && *beforeID != uuid.Nil {
		query = query.Where("rooms.id < ?", *beforeID)
	}
	err := query.
		Preload("Members").
		Order("rooms.id DESC").
		Limit(limit).
		Find(&rooms).Error
	if err != nil {
		return nil, err
	}
	return rooms, nil
}

func (r *GormRepository) FindMember(ctx context.Context, roomID, userID uuid.UUID) (*RoomMember, error) {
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
		Raw("SELECT EXISTS(SELECT 1 FROM room_members WHERE room_id = ? AND user_id = ?)", roomID, userID).
		Scan(&exists).Error
	return exists, err
}

func (r *GormRepository) CountMembers(ctx context.Context, roomID uuid.UUID) (int64, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&RoomMember{}).
		Where("room_id = ?", roomID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *GormRepository) ListMemberIDs(ctx context.Context, roomID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	if err := r.db.WithContext(ctx).Model(&RoomMember{}).
		Where("room_id = ?", roomID).
		Pluck("user_id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *GormRepository) AddMemberTx(ctx context.Context, tx *gorm.DB, m *RoomMember) error {
	return tx.WithContext(ctx).Create(m).Error
}

func (r *GormRepository) RemoveMember(ctx context.Context, roomID, userID uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Where("room_id = ? AND user_id = ?", roomID, userID).
		Delete(&RoomMember{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrTargetNotRoomMember
	}
	return nil
}
