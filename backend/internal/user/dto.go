package user

import (
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/httpx"
	"github.com/Chheangseng/chat-system/backend/internal/platform/optional"
	"github.com/google/uuid"
)

type RegisterRequest struct {
	Username string  `json:"username" binding:"required,min=3,max=50"`
	Name     *string `json:"name" binding:"omitempty,max=100"`
	Email    string  `json:"email" binding:"required,email,max=255"`
	Password string  `json:"password" binding:"required,min=6,max=72"`
}

type LoginRequest struct {
	Username string `json:"username" binding:"required,min=3,max=50"`
	Password string `json:"password" binding:"required,min=1,max=72"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required,min=10"`
}

// UpdateMeRequest uses three-state optional fields so omitted vs explicit null vs value are distinct.
type UpdateMeRequest struct {
	Name     optional.Field[string] `json:"name"`
	Username optional.Field[string] `json:"username"`
	Email    optional.Field[string] `json:"email"`
}

type ListUsersQuery struct {
	httpx.CursorQuery
	Q string `form:"q" binding:"omitempty,max=100"`
}

type UserResponse struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	Name      *string   `json:"name,omitempty"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type PublicUserResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      *string   `json:"name,omitempty"`
	Email     string    `json:"email"`
	Online    bool      `json:"online"`
	CreatedAt time.Time `json:"created_at"`
}

type ListUsersResponse struct {
	Users      []PublicUserResponse `json:"users"`
	NextCursor *uuid.UUID           `json:"next_cursor,omitempty"`
	HasMore    bool                 `json:"has_more"`
}

type AuthResponse struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token,omitempty"`
	ExpiresIn    int          `json:"expires_in,omitempty"`
	User         UserResponse `json:"user"`
}

func toUserResponse(u *User) UserResponse {
	return UserResponse{
		ID:        u.ID,
		Username:  u.Username,
		Name:      u.Name,
		Email:     u.Email,
		CreatedAt: u.CreatedAt.UTC(),
	}
}

func toPublicUserResponse(u *User) PublicUserResponse {
	return PublicUserResponse{
		ID:        u.ID,
		Name:      u.Name,
		Email:     u.Email,
		CreatedAt: u.CreatedAt.UTC(),
	}
}
