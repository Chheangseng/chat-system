export interface MessageDTO {
  id: string
  room_id: string
  sender_id: string
  sender_name?: string
  content: string
  created_at: string
  updated_at?: string
}

export type MessageDeliveryStatus = 'sending' | 'sent' | 'failed'

export interface ChatMessage extends MessageDTO {
  status?: MessageDeliveryStatus
  clientId?: string
  senderName?: string
  senderAvatarUrl?: string
}

export interface SendMessageRequest {
  content: string
}

export interface UpdateMessageRequest {
  content: string
}

export interface UserDTO {
  id: string
  username: string
  name?: string
  email: string
  created_at: string
}

export interface PublicUserDTO {
  id: string
  name?: string
  email: string
  created_at: string
}

export interface UpdateMeRequest {
  name?: string
  username?: string
  email?: string
}

export interface AuthResponse {
  access_token: string
  user: UserDTO
}

export type RoomType = 'direct' | 'group'
export type RoomFilterType = 'all' | RoomType
export type MemberRole = 'owner' | 'member'

export interface RoomMemberDTO {
  user_id: string
  role: MemberRole
  joined_at: string
}

export interface RoomDTO {
  id: string
  type: RoomType
  name?: string
  created_by?: string
  created_at: string
  members?: RoomMemberDTO[]
}

export type InviteStatus = 'pending' | 'accepted' | 'declined' | 'revoked'

export interface InviteDTO {
  id: string
  room_id: string
  inviter_id: string
  invitee_id: string
  status: InviteStatus
  created_at: string
  responded_at?: string
}

export interface MemberEventPayload {
  room_id: string
  user_id: string
}

export interface SenderProfile {
  id: string
  name: string
  avatarUrl?: string
}

export type RealtimeEvent =
  | {
      type: 'message.created'
      payload: MessageDTO
      timestamp: string
    }
  | {
      type: 'message.updated'
      payload: MessageDTO
      timestamp: string
    }
  | {
      type: 'message.deleted'
      payload: { room_id: string; message_id: string }
      timestamp: string
    }
  | {
      type: 'invite.received' | 'invite.accepted'
      payload: InviteDTO
      timestamp: string
    }
  | {
      type: 'member.left' | 'member.removed'
      payload: MemberEventPayload
      timestamp: string
    }
  | {
      type: 'error'
      payload: { message: string }
      timestamp: string
    }
