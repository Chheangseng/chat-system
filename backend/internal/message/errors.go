package message

import "github.com/Chheangseng/chat-system/backend/internal/platform/apperr"

const (
	CodeMessageNotFound  = "MESSAGE_NOT_FOUND"
	CodeNotMessageSender = "MESSAGE_NOT_SENDER"
	CodeEmptyMessage     = "MESSAGE_EMPTY"
	CodeMessageTooLong   = "MESSAGE_TOO_LONG"
	CodeInvalidCursor    = "MESSAGE_INVALID_CURSOR"
	CodeInvalidLimit     = "MESSAGE_INVALID_LIMIT"
	CodeInvalidMessageID = "MESSAGE_INVALID_ID"
	CodeInvalidReplyTo   = "MESSAGE_INVALID_REPLY_TO"
	CodeInvalidEmoji     = "MESSAGE_INVALID_EMOJI"
)

func MessageNotFound(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrMessageNotFound
	}
	return apperr.NotFound(CodeMessageNotFound, "message not found", cause)
}

func NotMessageSender() *apperr.AppError {
	return apperr.Forbidden(CodeNotMessageSender, "only the message sender can edit this message", ErrNotMessageSender)
}

func CannotDeleteMessage() *apperr.AppError {
	return apperr.Forbidden(CodeNotMessageSender, "you do not have permission to delete this message", ErrNotMessageSender)
}

func EmptyMessage() *apperr.AppError {
	return apperr.BadRequest(CodeEmptyMessage, "message content cannot be empty", ErrEmptyMessage)
}

func MessageTooLong() *apperr.AppError {
	return apperr.BadRequest(CodeMessageTooLong, "message content exceeds 4000 characters", ErrMessageTooLong)
}

func InvalidCursor(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidCursor, "invalid cursor", cause)
}

func InvalidLimit(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidLimit, "invalid limit", cause)
}

func InvalidMessageID(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidMessageID, "invalid messageId", cause)
}

func InvalidReplyTo() *apperr.AppError {
	return apperr.BadRequest(CodeInvalidReplyTo, "reply_to_id does not reference an active message in this room", nil)
}

func InvalidEmoji() *apperr.AppError {
	return apperr.BadRequest(CodeInvalidEmoji, "emoji must be between 1 and 32 characters", nil)
}
