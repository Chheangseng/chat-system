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
		return nil, apperr.Conflict("USER_ALREADY_EXISTS", "username or email already exists", ErrUserAlreadyExists)
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return nil, apperr.Internal("failed to register user", fmt.Errorf("hash password: %w", err))
	}

	u := &User{
		Username:     username,
		Email:        email,
		PasswordHash: hash,
	}
	if err := s.repo.Create(ctx, u); err != nil {
		if apperr.IsUniqueViolation(err) {
			return nil, apperr.Conflict("USER_ALREADY_EXISTS", "username or email already exists", fmt.Errorf("%w: %w", ErrUserAlreadyExists, err))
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

	identifier := strings.TrimSpace(req.Identifier)
	if strings.Contains(identifier, "@") {
		identifier = strings.ToLower(identifier)
	}

	u, err := s.repo.FindByIdentifier(ctx, identifier)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, apperr.Unauthorized("INVALID_CREDENTIALS", "invalid credentials", ErrInvalidCredentials)
		}
		return nil, apperr.Internal("failed to login", fmt.Errorf("find user by identifier: %w", err))
	}

	if !auth.ComparePassword(u.PasswordHash, req.Password) {
		return nil, apperr.Unauthorized("INVALID_CREDENTIALS", "invalid credentials", ErrInvalidCredentials)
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
			return nil, apperr.NotFound("USER_NOT_FOUND", "user not found", fmt.Errorf("user %s: %w", id, err))
		}
		return nil, apperr.Internal("failed to load profile", fmt.Errorf("find user %s: %w", id, err))
	}
	resp := toUserResponse(u)
	return &resp, nil
}

func (s *Service) Exists(ctx context.Context, id uuid.UUID) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return s.repo.ExistsByID(ctx, id)
}
