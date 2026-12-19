package apperr

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	pgUniqueViolationCode     = "23505"
	pgForeignKeyViolationCode = "23503"
	pgCheckViolationCode      = "23514"
)

// AppError represents a structured application error that decouples domain/service
// logic from HTTP transport while carrying safe public details and wrapped causes.
type AppError struct {
	Code       string `json:"code"`
	HTTPStatus int    `json:"-"`
	Message    string `json:"message"`
	Details    any    `json:"details,omitempty"`
	Err        error  `json:"-"`
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error {
	return e.Err
}

func (e *AppError) WithDetails(details any) *AppError {
	cp := *e
	cp.Details = details
	return &cp
}

func New(code string, httpStatus int, message string, err error) *AppError {
	return &AppError{
		Code:       code,
		HTTPStatus: httpStatus,
		Message:    message,
		Err:        err,
	}
}

func BadRequest(code, message string, err error) *AppError {
	return New(code, http.StatusBadRequest, message, err)
}

func Unauthorized(code, message string, err error) *AppError {
	return New(code, http.StatusUnauthorized, message, err)
}

func Forbidden(code, message string, err error) *AppError {
	return New(code, http.StatusForbidden, message, err)
}

func NotFound(code, message string, err error) *AppError {
	return New(code, http.StatusNotFound, message, err)
}

func Conflict(code, message string, err error) *AppError {
	return New(code, http.StatusConflict, message, err)
}

func Gone(code, message string, err error) *AppError {
	return New(code, http.StatusGone, message, err)
}

func PayloadTooLarge(code, message string, err error) *AppError {
	return New(code, http.StatusRequestEntityTooLarge, message, err)
}

func UnprocessableEntity(code, message string, err error) *AppError {
	return New(code, http.StatusUnprocessableEntity, message, err)
}

func TooManyRequests(code, message string, err error) *AppError {
	return New(code, http.StatusTooManyRequests, message, err)
}

func ServiceUnavailable(code, message string, err error) *AppError {
	return New(code, http.StatusServiceUnavailable, message, err)
}

func Internal(message string, err error) *AppError {
	if message == "" {
		message = "an unexpected internal error occurred"
	}
	return New("INTERNAL_ERROR", http.StatusInternalServerError, message, err)
}

// IsUniqueViolation reports whether err wraps a PostgreSQL unique_violation (23505).
func IsUniqueViolation(err error) bool {
	return isPGCode(err, pgUniqueViolationCode)
}

// IsForeignKeyViolation reports whether err wraps a PostgreSQL foreign_key_violation (23503).
func IsForeignKeyViolation(err error) bool {
	return isPGCode(err, pgForeignKeyViolationCode)
}

// IsCheckViolation reports whether err wraps a PostgreSQL check_violation (23514).
func IsCheckViolation(err error) bool {
	return isPGCode(err, pgCheckViolationCode)
}

func isPGCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
