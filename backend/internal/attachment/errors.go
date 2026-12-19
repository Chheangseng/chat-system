package attachment

import "github.com/Chheangseng/chat-system/backend/internal/platform/apperr"

const (
	CodeNotFound           = "ATTACHMENT_NOT_FOUND"
	CodeInvalidID          = "ATTACHMENT_INVALID_ID"
	CodeInvalidContentType = "ATTACHMENT_INVALID_CONTENT_TYPE"
	CodeFileTooLarge       = "ATTACHMENT_FILE_TOO_LARGE"
	CodeNotUploaded        = "ATTACHMENT_NOT_UPLOADED"
	CodeForbidden          = "ATTACHMENT_FORBIDDEN"
	CodeUnavailable        = "ATTACHMENT_STORAGE_UNAVAILABLE"
	CodeSizeMismatch       = "ATTACHMENT_SIZE_MISMATCH"
)

func NotFound(cause error) *apperr.AppError {
	return apperr.NotFound(CodeNotFound, "attachment not found", cause)
}

func InvalidID(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidID, "invalid attachmentId", cause)
}

func InvalidContentType(msg string) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidContentType, msg, nil)
}

func FileTooLarge() *apperr.AppError {
	return apperr.PayloadTooLarge(CodeFileTooLarge, "attachment exceeds maximum size of 25 MB", nil)
}

func NotUploaded(cause error) *apperr.AppError {
	return apperr.Conflict(CodeNotUploaded, "file has not been uploaded to object storage yet", cause)
}

func Forbidden(msg string) *apperr.AppError {
	return apperr.Forbidden(CodeForbidden, msg, nil)
}

func Unavailable() *apperr.AppError {
	return apperr.ServiceUnavailable(CodeUnavailable, "object storage is currently unavailable", nil)
}

func SizeMismatch(msg string) *apperr.AppError {
	return apperr.UnprocessableEntity(CodeSizeMismatch, msg, nil)
}
