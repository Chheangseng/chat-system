package room

import "github.com/Chheangseng/chat-system/backend/internal/platform/apperr"

const (
	CodeRoomNotFound         = "ROOM_NOT_FOUND"
	CodeNotRoomMember        = "ROOM_NOT_MEMBER"
	CodeNotRoomOwner         = "ROOM_NOT_OWNER"
	CodeDirectRoomExists     = "ROOM_DIRECT_ALREADY_EXISTS"
	CodeCannotChatWithSelf   = "ROOM_CANNOT_CHAT_WITH_SELF"
	CodeOwnerCannotLeave     = "ROOM_OWNER_CANNOT_LEAVE"
	CodeCannotRemoveOwner    = "ROOM_CANNOT_REMOVE_OWNER"
	CodeCannotRemoveInDirect = "ROOM_CANNOT_REMOVE_IN_DIRECT"
	CodeTargetUserNotFound   = "ROOM_TARGET_USER_NOT_FOUND"
	CodeTargetNotRoomMember  = "ROOM_TARGET_NOT_MEMBER"
	CodeInvalidRoomID        = "ROOM_INVALID_ID"
	CodeInvalidUserID        = "ROOM_INVALID_USER_ID"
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
	return apperr.BadRequest(CodeOwnerCannotLeave, "room owner cannot leave the room", ErrOwnerCannotLeave)
}

func CannotRemoveOwner() *apperr.AppError {
	return apperr.BadRequest(CodeCannotRemoveOwner, "cannot remove the room owner", ErrCannotRemoveOwner)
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
