package invite

import "github.com/Chheangseng/chat-system/backend/internal/platform/apperr"

const (
	CodeInviteNotFound         = "INVITE_NOT_FOUND"
	CodeInviteAlreadyPending   = "INVITE_ALREADY_PENDING"
	CodeAlreadyRoomMember      = "INVITE_ALREADY_ROOM_MEMBER"
	CodeCannotInviteSelf       = "INVITE_CANNOT_INVITE_SELF"
	CodeInviteNotPending       = "INVITE_NOT_PENDING"
	CodeNotInviteRecipient     = "INVITE_NOT_RECIPIENT"
	CodeDirectRoomInviteDenied = "INVITE_DIRECT_ROOM_DENIED"
	CodeInviteeNotFound        = "INVITE_INVITEE_NOT_FOUND"
	CodeInvalidInviteID        = "INVITE_INVALID_ID"
	CodeInvalidCursor          = "INVITE_INVALID_CURSOR"
)

func InviteNotFound(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrInviteNotFound
	}
	return apperr.NotFound(CodeInviteNotFound, "invite not found", cause)
}

func InviteAlreadyPending(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrInviteAlreadyPending
	}
	return apperr.Conflict(CodeInviteAlreadyPending, "user already has a pending invite to this room", cause)
}

func AlreadyRoomMember(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrAlreadyRoomMember
	}
	return apperr.Conflict(CodeAlreadyRoomMember, "user is already a member of this room", cause)
}

func CannotInviteSelf() *apperr.AppError {
	return apperr.BadRequest(CodeCannotInviteSelf, "cannot invite yourself", ErrCannotInviteSelf)
}

func InviteNotPending() *apperr.AppError {
	return apperr.BadRequest(CodeInviteNotPending, "invite is no longer pending", ErrInviteNotPending)
}

func NotInviteRecipient() *apperr.AppError {
	return apperr.Forbidden(CodeNotInviteRecipient, "only the invitee can respond to this invite", ErrNotInviteRecipient)
}

func DirectRoomInviteDenied() *apperr.AppError {
	return apperr.BadRequest(CodeDirectRoomInviteDenied, "cannot invite a third user to a direct room", ErrDirectRoomInviteDenied)
}

func InviteeNotFound(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrInviteeNotFound
	}
	return apperr.NotFound(CodeInviteeNotFound, "invitee user not found", cause)
}

func InvalidInviteID(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidInviteID, "invalid inviteId", cause)
}

func InvalidCursor(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidCursor, "invalid before cursor UUID", cause)
}
