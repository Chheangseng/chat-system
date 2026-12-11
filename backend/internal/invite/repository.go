package invite

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInviteNotFound         = errors.New("invite not found")
	ErrInviteAlreadyPending   = errors.New("user already has a pending invite to this room")
	ErrAlreadyRoomMember      = errors.New("user is already a member of this room")
	ErrCannotInviteSelf       = errors.New("cannot invite yourself")
	ErrInviteNotPending       = errors.New("invite is no longer pending")
	ErrNotInviteRecipient     = errors.New("only the invitee can respond to this invite")
	ErrDirectRoomInviteDenied = errors.New("cannot invite a third user to a direct room")
	ErrInviteeNotFound        = errors.New("invitee user not found")
)

type Repository interface {
	DB() *gorm.DB
	Create(ctx context.Context, inv *RoomInvite) error
	CreatePendingInTx(ctx context.Context, tx *gorm.DB, roomID, inviterID, inviteeID uuid.UUID) (any, error)
	FindByID(ctx context.Context, id uuid.UUID) (*RoomInvite, error)
	HasPendingInvite(ctx context.Context, roomID, inviteeID uuid.UUID) (bool, error)
	ListPendingByInvitee(ctx context.Context, inviteeID uuid.UUID, beforeID *uuid.UUID, limit int) ([]RoomInvite, error)
	ListByRoom(ctx context.Context, roomID uuid.UUID, beforeID *uuid.UUID, limit int) ([]RoomInvite, error)
	UpdateTx(ctx context.Context, tx *gorm.DB, inv *RoomInvite) error
	Update(ctx context.Context, inv *RoomInvite) error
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

func (r *GormRepository) Create(ctx context.Context, inv *RoomInvite) error {
	return r.db.WithContext(ctx).Create(inv).Error
}

func (r *GormRepository) CreatePendingInTx(ctx context.Context, tx *gorm.DB, roomID, inviterID, inviteeID uuid.UUID) (any, error) {
	inv := &RoomInvite{
		RoomID:    roomID,
		InviterID: inviterID,
		InviteeID: inviteeID,
		Status:    StatusPending,
	}
	if err := tx.WithContext(ctx).Create(inv).Error; err != nil {
		return nil, err
	}
	return toInviteResponse(inv), nil
}

func (r *GormRepository) FindByID(ctx context.Context, id uuid.UUID) (*RoomInvite, error) {
	var inv RoomInvite
	if err := r.db.WithContext(ctx).First(&inv, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInviteNotFound
		}
		return nil, err
	}
	return &inv, nil
}

func (r *GormRepository) HasPendingInvite(ctx context.Context, roomID, inviteeID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.WithContext(ctx).
		Raw("SELECT EXISTS(SELECT 1 FROM room_invites WHERE room_id = ? AND invitee_id = ? AND status = ?)", roomID, inviteeID, StatusPending).
		Scan(&exists).Error
	return exists, err
}

func (r *GormRepository) ListPendingByInvitee(ctx context.Context, inviteeID uuid.UUID, beforeID *uuid.UUID, limit int) ([]RoomInvite, error) {
	var invites []RoomInvite
	query := r.db.WithContext(ctx).
		Where("invitee_id = ? AND status = ?", inviteeID, StatusPending)
	if beforeID != nil && *beforeID != uuid.Nil {
		query = query.Where("id < ?", *beforeID)
	}
	if err := query.Order("id DESC").Limit(limit).Find(&invites).Error; err != nil {
		return nil, err
	}
	return invites, nil
}

func (r *GormRepository) ListByRoom(ctx context.Context, roomID uuid.UUID, beforeID *uuid.UUID, limit int) ([]RoomInvite, error) {
	var invites []RoomInvite
	query := r.db.WithContext(ctx).
		Where("room_id = ?", roomID)
	if beforeID != nil && *beforeID != uuid.Nil {
		query = query.Where("id < ?", *beforeID)
	}
	if err := query.Order("id DESC").Limit(limit).Find(&invites).Error; err != nil {
		return nil, err
	}
	return invites, nil
}

func (r *GormRepository) UpdateTx(ctx context.Context, tx *gorm.DB, inv *RoomInvite) error {
	return tx.WithContext(ctx).Save(inv).Error
}

func (r *GormRepository) Update(ctx context.Context, inv *RoomInvite) error {
	return r.db.WithContext(ctx).Save(inv).Error
}
