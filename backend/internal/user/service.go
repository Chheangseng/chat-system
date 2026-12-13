package user

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/google/uuid"
)

const (
	DefaultPageLimit = 25
	MaxPageLimit     = 100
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

type Service struct {
	repo       Repository
	jwtManager *auth.JWTManager
}

func NewService(repo Repository, jwtManager *auth.JWTManager) *Service {
	return &Service{
		repo:       repo,
		jwtManager: jwtManager,
	}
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

	token, err := s.jwtManager.Generate(u.ID, u.Username)
	if err != nil {
		return nil, apperr.Internal("failed to generate access token", fmt.Errorf("generate jwt for user %s: %w", u.ID, err))
	}

	return &AuthResponse{
		AccessToken: token,
		User:        toUserResponse(u),
	}, nil
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (*AuthResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	username := strings.TrimSpace(req.Username)

	u, err := s.repo.FindByIdentifier(ctx, username)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, InvalidCredentials(nil)
		}
		return nil, apperr.Internal("failed to login", fmt.Errorf("find user by identifier: %w", err))
	}

	if !auth.ComparePassword(u.PasswordHash, req.Password) {
		return nil, InvalidCredentials(nil)
	}

	token, err := s.jwtManager.Generate(u.ID, u.Username)
	if err != nil {
		return nil, apperr.Internal("failed to generate access token", fmt.Errorf("generate jwt for user %s: %w", u.ID, err))
	}

	return &AuthResponse{
		AccessToken: token,
		User:        toUserResponse(u),
	}, nil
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

func (s *Service) UpdateMe(ctx context.Context, id uuid.UUID, req UpdateMeRequest) (*UserResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.Name == nil && req.Username == nil && req.Email == nil {
		return nil, InvalidUserUpdate("at least one field must be provided")
	}

	var nextUsername *string
	if req.Username != nil {
		trimmed := strings.TrimSpace(*req.Username)
		if len(trimmed) < 3 {
			return nil, InvalidUserUpdate("username must be at least 3 characters")
		}
		nextUsername = &trimmed
	}

	var nextEmail *string
	if req.Email != nil {
		normalized := strings.ToLower(strings.TrimSpace(*req.Email))
		nextEmail = &normalized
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

	if req.Name != nil {
		u.Name = normalizeOptionalName(req.Name)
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
	for i := range users {
		out = append(out, toPublicUserResponse(&users[i]))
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

func (s *Service) FindDisplayNamesByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.repo.FindDisplayNamesByIDs(ctx, ids)
}
