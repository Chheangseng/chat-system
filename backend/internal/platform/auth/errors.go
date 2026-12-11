package auth

import "github.com/Chheangseng/chat-system/backend/internal/platform/apperr"

const (
	CodeMissingToken = "AUTH_MISSING_TOKEN"
	CodeInvalidToken = "AUTH_INVALID_TOKEN"
	CodeUnauthorized = "AUTH_UNAUTHORIZED"
)

func MissingToken() *apperr.AppError {
	return apperr.Unauthorized(CodeMissingToken, "missing authorization token", nil)
}

func InvalidToken(cause error) *apperr.AppError {
	return apperr.Unauthorized(CodeInvalidToken, "invalid or expired token", cause)
}

func Unauthorized() *apperr.AppError {
	return apperr.Unauthorized(CodeUnauthorized, "unauthorized", nil)
}
