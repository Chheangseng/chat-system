package user

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrUserAlreadyExists  = errors.New("username or email already exists")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

type Repository interface {
	Create(ctx context.Context, u *User) error
	Update(ctx context.Context, u *User) error
	FindByID(ctx context.Context, id uuid.UUID) (*User, error)
	FindByIdentifier(ctx context.Context, identifier string) (*User, error)
	ExistsByUsernameOrEmail(ctx context.Context, username, email string) (bool, error)
	ExistsByUsernameOrEmailExcludingID(ctx context.Context, excludeID uuid.UUID, username, email *string) (bool, error)
	ExistsByID(ctx context.Context, id uuid.UUID) (bool, error)
	FindExistingIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]struct{}, error)
	FindDisplayNamesByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
	List(ctx context.Context, search string, beforeID *uuid.UUID, limit int) ([]User, error)
}

type GormRepository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Create(ctx context.Context, u *User) error {
	return r.db.WithContext(ctx).Create(u).Error
}

func (r *GormRepository) Update(ctx context.Context, u *User) error {
	return r.db.WithContext(ctx).Save(u).Error
}

func (r *GormRepository) FindByID(ctx context.Context, id uuid.UUID) (*User, error) {
	var u User
	if err := r.db.WithContext(ctx).First(&u, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *GormRepository) FindByIdentifier(ctx context.Context, identifier string) (*User, error) {
	normalized := strings.ToLower(strings.TrimSpace(identifier))
	var u User
	if err := r.db.WithContext(ctx).
		Where("LOWER(email) = ? OR LOWER(username) = ?", normalized, normalized).
		First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *GormRepository) ExistsByUsernameOrEmail(ctx context.Context, username, email string) (bool, error) {
	var exists bool
	err := r.db.WithContext(ctx).
		Raw(
			"SELECT EXISTS(SELECT 1 FROM users WHERE (LOWER(username) = LOWER(?) OR LOWER(email) = LOWER(?)) AND deleted_at IS NULL)",
			username, email,
		).
		Scan(&exists).Error
	return exists, err
}

func (r *GormRepository) ExistsByUsernameOrEmailExcludingID(ctx context.Context, excludeID uuid.UUID, username, email *string) (bool, error) {
	if username == nil && email == nil {
		return false, nil
	}
	query := r.db.WithContext(ctx).Model(&User{}).Where("id <> ?", excludeID)
	switch {
	case username != nil && email != nil:
		query = query.Where("(LOWER(username) = LOWER(?) OR LOWER(email) = LOWER(?))", *username, *email)
	case username != nil:
		query = query.Where("LOWER(username) = LOWER(?)", *username)
	default:
		query = query.Where("LOWER(email) = LOWER(?)", *email)
	}
	var count int64
	if err := query.Limit(1).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *GormRepository) ExistsByID(ctx context.Context, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.WithContext(ctx).
		Raw("SELECT EXISTS(SELECT 1 FROM users WHERE id = ? AND deleted_at IS NULL)", id).
		Scan(&exists).Error
	return exists, err
}

// FindExistingIDs checks a batch of user IDs in a single indexed query (eliminates N+1 checks).
func (r *GormRepository) FindExistingIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]struct{}, error) {
	result := make(map[uuid.UUID]struct{}, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	var found []uuid.UUID
	if err := r.db.WithContext(ctx).
		Model(&User{}).
		Where("id IN ? AND deleted_at IS NULL", ids).
		Pluck("id", &found).Error; err != nil {
		return nil, err
	}
	for _, id := range found {
		result[id] = struct{}{}
	}
	return result, nil
}

func (r *GormRepository) FindDisplayNamesByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	result := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return result, nil
	}

	var users []User
	if err := r.db.WithContext(ctx).
		Model(&User{}).
		Select("id", "name", "username").
		Where("id IN ?", ids).
		Find(&users).Error; err != nil {
		return nil, err
	}

	for _, u := range users {
		display := u.Username
		if u.Name != nil {
			if trimmed := strings.TrimSpace(*u.Name); trimmed != "" {
				display = trimmed
			}
		}
		result[u.ID] = display
	}
	return result, nil
}

func (r *GormRepository) List(ctx context.Context, search string, beforeID *uuid.UUID, limit int) ([]User, error) {
	var users []User
	query := r.db.WithContext(ctx).Model(&User{}).Select("id", "username", "name", "email", "created_at")
	if search != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
		pattern := "%" + escaped + "%"
		query = query.Where("(COALESCE(name, '') || ' ' || username || ' ' || email) ILIKE ? ESCAPE '\\'", pattern)
	}
	if beforeID != nil && *beforeID != uuid.Nil {
		query = query.Where("id < ?", *beforeID)
	}
	if err := query.Order("id DESC").Limit(limit).Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}
