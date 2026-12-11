export interface MessageDTO {
  id: string
  room_id: string
  sender_id: string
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
  email: string
  created_at: string
}

export interface AuthResponse {
  access_token: string
  user: UserDTO
}

export type RoomType = 'direct' | 'group'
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
      type: 'invite.received' | 'invite.accepted' | 'member.left' | 'member.removed'
      payload: Record<string, unknown>
      timestamp: string
    }
  | {
      type: 'error'
      payload: { message: string }
      timestamp: string
    }
