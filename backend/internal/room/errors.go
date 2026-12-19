package room

import "github.com/Chheangseng/chat-system/backend/internal/platform/apperr"

const (
	CodeRoomNotFound         = "ROOM_NOT_FOUND"
	CodeNotRoomMember        = "ROOM_NOT_MEMBER"
	CodeNotRoomOwner         = "ROOM_NOT_OWNER"
	CodeInsufficientRole     = "ROOM_INSUFFICIENT_ROLE"
	CodeRoomFrozen           = "ROOM_FROZEN"
	CodeRoomArchived         = "ROOM_ARCHIVED"
	CodeRoomPrivate          = "ROOM_PRIVATE"
	CodeMemberMuted          = "ROOM_MEMBER_MUTED"
	CodeMemberBanned         = "ROOM_MEMBER_BANNED"
	CodeDirectRoomExists     = "ROOM_DIRECT_EXISTS"
	CodeCannotChatWithSelf   = "ROOM_CANNOT_CHAT_WITH_SELF"
	CodeOwnerCannotLeave     = "ROOM_OWNER_CANNOT_LEAVE"
	CodeCannotRemoveOwner    = "ROOM_CANNOT_REMOVE_OWNER"
	CodeCannotRemoveInDirect = "ROOM_CANNOT_REMOVE_IN_DIRECT"
	CodeTargetUserNotFound   = "ROOM_TARGET_USER_NOT_FOUND"
	CodeTargetNotRoomMember  = "ROOM_TARGET_NOT_MEMBER"
	CodeInvalidRoomID        = "ROOM_INVALID_ID"
	CodeInvalidUserID        = "ROOM_INVALID_USER_ID"
	CodeInvalidCursor        = "ROOM_INVALID_CURSOR"
	CodeInvalidLimit         = "ROOM_INVALID_LIMIT"
	CodeInvalidRoomUpdate    = "ROOM_INVALID_UPDATE"
)

func RoomNotFound(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrRoomNotFound
	}
	return apperr.NotFound(CodeRoomNotFound, "room not found", cause)
}

func NotRoomMember(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrNotRoomMember
	}
	return apperr.Forbidden(CodeNotRoomMember, "user is not a member of this room", cause)
}

func NotRoomOwner(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrNotRoomOwner
	}
	return apperr.Forbidden(CodeNotRoomOwner, "only the room owner can perform this action", cause)
}

func InsufficientRole(msg string) *apperr.AppError {
	if msg == "" {
		msg = "insufficient room role for this action"
	}
	return apperr.Forbidden(CodeInsufficientRole, msg, ErrInsufficientRole)
}

func RoomFrozen() *apperr.AppError {
	return apperr.Conflict(CodeRoomFrozen, "room is frozen and read-only", ErrRoomFrozen)
}

func RoomArchived() *apperr.AppError {
	return apperr.Conflict(CodeRoomArchived, "room is archived and immutable", ErrRoomArchived)
}

func RoomPrivate() *apperr.AppError {
	return apperr.Forbidden(CodeRoomPrivate, "cannot join a private room without an invite", ErrRoomPrivate)
}

func MemberMuted() *apperr.AppError {
	return apperr.Forbidden(CodeMemberMuted, "you are muted in this room", ErrMemberMuted)
}

func MemberBanned() *apperr.AppError {
	return apperr.Forbidden(CodeMemberBanned, "you are banned from this room", ErrMemberBanned)
}

func DirectRoomExists(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrDirectRoomExists
	}
	return apperr.Conflict(CodeDirectRoomExists, "direct room already exists between these users", cause)
}

func CannotChatWithSelf() *apperr.AppError {
	return apperr.BadRequest(CodeCannotChatWithSelf, "cannot create a direct room with yourself", ErrCannotChatWithSelf)
}

func OwnerCannotLeave() *apperr.AppError {
	return apperr.BadRequest(CodeOwnerCannotLeave, "room owner must transfer ownership before leaving", ErrOwnerCannotLeave)
}

func CannotRemoveOwner() *apperr.AppError {
	return apperr.BadRequest(CodeCannotRemoveOwner, "cannot remove or moderate the room owner", ErrCannotRemoveOwner)
}

func CannotRemoveInDirect() *apperr.AppError {
	return apperr.BadRequest(CodeCannotRemoveInDirect, "cannot remove members from a direct room", ErrCannotRemoveInDirect)
}

func TargetUserNotFound(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrTargetUserNotFound
	}
	return apperr.NotFound(CodeTargetUserNotFound, "target user not found", cause)
}

func TargetNotRoomMember(cause error) *apperr.AppError {
	if cause == nil {
		cause = ErrTargetNotRoomMember
	}
	return apperr.NotFound(CodeTargetNotRoomMember, "target user is not a member of this room", cause)
}

func InvalidRoomID(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidRoomID, "invalid roomId", cause)
}

func InvalidUserID(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidUserID, "invalid userId", cause)
}

func InvalidCursor(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidCursor, "invalid before cursor UUID", cause)
}

func InvalidLimit(cause error) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidLimit, "invalid limit", cause)
}

func InvalidRoomUpdate(msg string) *apperr.AppError {
	return apperr.BadRequest(CodeInvalidRoomUpdate, msg, nil)
}
