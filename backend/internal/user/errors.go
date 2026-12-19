package user

import "github.com/Chheangseng/chat-system/backend/internal/platform/apperr"

const (
	CodeUserNotFound       = "USER_NOT_FOUND"
	CodeUserAlreadyExists  = "USER_ALREADY_EXISTS"
	CodeInvalidCredentials = "USER_INVALID_CREDENTIALS"
	CodeInvalidUserUpdate  = "USER_INVALID_UPDATE"
	CodeInvalidCursor      = "USER_INVALID_CURSOR"
)

func UserNotFound(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrUserNotFound
	}
	return apperr.NotFound(CodeUserNotFound, "user not found", cause)
}

func UserAlreadyExists(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrUserAlreadyExists
	}
	return apperr.Conflict(CodeUserAlreadyExists, "username or email already exists", cause)
}

func InvalidCredentials(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrInvalidCredentials
	}
	return apperr.Unauthorized(CodeInvalidCredentials, "invalid credentials", cause)
}

func InvalidUserUpdate(message string) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidUserUpdate, message, nil)
}

func InvalidCursor(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidCursor, "invalid before cursor UUID", cause)
}
