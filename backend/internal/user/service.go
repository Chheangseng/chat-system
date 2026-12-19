package user

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/redisx"
	"github.com/google/uuid"
)

const (
	DefaultPageLimit = 25
	MaxPageLimit     = 100
	displayNameTTL   = 5 * time.Minute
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

func normalizeOptionalName(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func displayNameCacheKey(id uuid.UUID) string {
	return "user:dn:" + id.String()
}

type Service struct {
	repo       Repository
	jwtManager *auth.JWTManager
	cache      *redisx.Cache
	presence   *redisx.PresenceStore
}

func NewService(repo Repository, jwtManager *auth.JWTManager) *Service {
	return &Service{
		repo:       repo,
		jwtManager: jwtManager,
	}
}

func (s *Service) WithCache(cache *redisx.Cache) *Service {
	s.cache = cache
	return s
}

func (s *Service) WithPresence(presence *redisx.PresenceStore) *Service {
	s.presence = presence
	return s
}

func (s *Service) buildAuthResponse(u *User) (*AuthResponse, error) {
	accessToken, err := s.jwtManager.Generate(u.ID, u.Username)
	if err != nil {
		return nil, apperr.Internal("failed to generate access token", fmt.Errorf("generate jwt for user %s: %w", u.ID, err))
	}
	refreshToken, err := s.jwtManager.GenerateRefresh(u.ID, u.Username)
	if err != nil {
		return nil, apperr.Internal("failed to generate refresh token", fmt.Errorf("generate refresh jwt for user %s: %w", u.ID, err))
	}
	return &AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int(s.jwtManager.AccessExpiresIn().Seconds()),
		User:         toUserResponse(u),
	}, nil
}

func (s *Service) Register(ctx context.Context, req RegisterRequest) (*AuthResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	username := strings.TrimSpace(req.Username)
	email := strings.ToLower(strings.TrimSpace(req.Email))

	exists, err := s.repo.ExistsByUsernameOrEmail(ctx, username, email)
	if err != nil {
		return nil, apperr.Internal("failed to register user", fmt.Errorf("check user existence (%s): %w", email, err))
	}
	if exists {
		return nil, UserAlreadyExists(nil)
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return nil, apperr.Internal("failed to register user", fmt.Errorf("hash password: %w", err))
	}

	u := &User{
		Username:     username,
		Name:         normalizeOptionalName(req.Name),
		Email:        email,
		PasswordHash: hash,
	}
	if err := s.repo.Create(ctx, u); err != nil {
		if apperr.IsUniqueViolation(err) {
			return nil, UserAlreadyExists(fmt.Errorf("%w: %w", ErrUserAlreadyExists, err))
		}
		return nil, apperr.Internal("failed to register user", fmt.Errorf("create user (%s): %w", email, err))
	}

	return s.buildAuthResponse(u)
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (*AuthResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	identifier := strings.ToLower(strings.TrimSpace(req.Username))

	u, err := s.repo.FindByIdentifier(ctx, identifier)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, InvalidCredentials(nil)
		}
		return nil, apperr.Internal("failed to login", fmt.Errorf("find user by identifier: %w", err))
	}

	if !auth.ComparePassword(u.PasswordHash, req.Password) {
		return nil, InvalidCredentials(nil)
	}

	return s.buildAuthResponse(u)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (*AuthResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	claims, err := s.jwtManager.VerifyRefresh(strings.TrimSpace(refreshToken))
	if err != nil {
		return nil, auth.InvalidToken(err)
	}

	u, err := s.repo.FindByID(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, auth.InvalidToken(err)
		}
		return nil, apperr.Internal("failed to refresh token", fmt.Errorf("find user %s: %w", claims.UserID, err))
	}

	return s.buildAuthResponse(u)
}

func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, UserNotFound(fmt.Errorf("user %s: %w", id, err))
		}
		return nil, apperr.Internal("failed to load profile", fmt.Errorf("find user %s: %w", id, err))
	}
	resp := toUserResponse(u)
	return &resp, nil
}

// UpdateMe enforces true three-state PATCH semantics:
//   - omitted field: unchanged
//   - explicit null on nullable field (name): cleared to NULL
//   - explicit null on required fields (username/email): rejected with 400
func (s *Service) UpdateMe(ctx context.Context, id uuid.UUID, req UpdateMeRequest) (*UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !req.Name.Set && !req.Username.Set && !req.Email.Set {
		return nil, InvalidUserUpdate("at least one field must be provided")
	}

	var nextUsername *string
	if req.Username.Set {
		if !req.Username.Valid {
			return nil, InvalidUserUpdate("username cannot be null")
		}
		trimmed := strings.TrimSpace(req.Username.Value)
		if len(trimmed) < 3 || len(trimmed) > 50 {
			return nil, InvalidUserUpdate("username must be between 3 and 50 characters")
		}
		nextUsername = &trimmed
	}

	var nextEmail *string
	if req.Email.Set {
		if !req.Email.Valid {
			return nil, InvalidUserUpdate("email cannot be null")
		}
		normalized := strings.ToLower(strings.TrimSpace(req.Email.Value))
		if len(normalized) > 255 {
			return nil, InvalidUserUpdate("email must be at most 255 characters")
		}
		if _, err := mail.ParseAddress(normalized); err != nil {
			return nil, InvalidUserUpdate("email must be a valid email address")
		}
		nextEmail = &normalized
	}

	if req.Name.Set && req.Name.Valid && len(strings.TrimSpace(req.Name.Value)) > 100 {
		return nil, InvalidUserUpdate("name must be at most 100 characters")
	}

	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, UserNotFound(fmt.Errorf("user %s: %w", id, err))
		}
		return nil, apperr.Internal("failed to load profile", fmt.Errorf("find user %s: %w", id, err))
	}

	if nextUsername != nil || nextEmail != nil {
		exists, err := s.repo.ExistsByUsernameOrEmailExcludingID(ctx, id, nextUsername, nextEmail)
		if err != nil {
			return nil, apperr.Internal("failed to update profile", fmt.Errorf("check user uniqueness %s: %w", id, err))
		}
		if exists {
			return nil, UserAlreadyExists(nil)
		}
	}

	if req.Name.Set {
		if !req.Name.Valid {
			u.Name = nil
		} else {
			u.Name = normalizeOptionalName(&req.Name.Value)
		}
	}
	if nextUsername != nil {
		u.Username = *nextUsername
	}
	if nextEmail != nil {
		u.Email = *nextEmail
	}

	if err := s.repo.Update(ctx, u); err != nil {
		if apperr.IsUniqueViolation(err) {
			return nil, UserAlreadyExists(fmt.Errorf("%w: %w", ErrUserAlreadyExists, err))
		}
		return nil, apperr.Internal("failed to update profile", fmt.Errorf("update user %s: %w", id, err))
	}

	if s.cache != nil {
		s.cache.Delete(ctx, displayNameCacheKey(u.ID))
	}

	resp := toUserResponse(u)
	return &resp, nil
}

func (s *Service) ListUsers(ctx context.Context, search string, beforeID *uuid.UUID, limit int) (*ListUsersResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	clamped := ClampLimit(limit)
	users, err := s.repo.List(ctx, strings.TrimSpace(search), beforeID, clamped+1)
	if err != nil {
		return nil, apperr.Internal("failed to list users", fmt.Errorf("list users: %w", err))
	}

	hasMore := len(users) > clamped
	if hasMore {
		users = users[:clamped]
	}

	out := make([]PublicUserResponse, 0, len(users))
	ids := make([]uuid.UUID, 0, len(users))
	for i := range users {
		out = append(out, toPublicUserResponse(&users[i]))
		ids = append(ids, users[i].ID)
	}

	if s.presence != nil && len(ids) > 0 {
		if onlineMap, err := s.presence.FilterOnline(ctx, ids); err == nil {
			for i := range out {
				out[i].Online = onlineMap[out[i].ID]
			}
		}
	}

	var nextCursor *uuid.UUID
	if hasMore && len(out) > 0 {
		lastID := out[len(out)-1].ID
		nextCursor = &lastID
	}

	return &ListUsersResponse{
		Users:      out,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *Service) Exists(ctx context.Context, id uuid.UUID) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return s.repo.ExistsByID(ctx, id)
}

func (s *Service) FindExistingIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]struct{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.repo.FindExistingIDs(ctx, ids)
}

func (s *Service) GetPresence(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	if s.presence == nil || len(ids) == 0 {
		return map[uuid.UUID]bool{}, nil
	}
	return s.presence.FilterOnline(ctx, ids)
}

func (s *Service) FindDisplayNamesByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	if s.cache == nil {
		return s.repo.FindDisplayNamesByIDs(ctx, ids)
	}

	result := make(map[uuid.UUID]string, len(ids))
	missing := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		var name string
		err := s.cache.GetOrLoad(ctx, displayNameCacheKey(id), displayNameTTL, &name, func(loadCtx context.Context) (any, error) {
			names, err := s.repo.FindDisplayNamesByIDs(loadCtx, []uuid.UUID{id})
			if err != nil {
				return nil, err
			}
			return names[id], nil
		})
		if err != nil {
			missing = append(missing, id)
			continue
		}
		if name != "" {
			result[id] = name
		}
	}
	if len(missing) > 0 {
		names, err := s.repo.FindDisplayNamesByIDs(ctx, missing)
		if err != nil {
			return nil, err
		}
		for k, v := range names {
			result[k] = v
		}
	}
	return result, nil
}
