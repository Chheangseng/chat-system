export interface AttachmentDTO {
  id: string
  room_id: string
  uploader_id: string
  message_id?: string
  filename: string
  content_type: string
  size_bytes: number
  status: 'pending' | 'ready' | 'attached' | 'rejected'
  download_url?: string
  created_at: string
}

export interface ReactionSummary {
  emoji: string
  count: number
  user_ids: string[]
}

export interface MessageDTO {
  id: string
  room_id: string
  sender_id: string
  sender_name?: string
  seq?: number
  client_msg_id?: string
  kind?: 'text' | 'system'
  content: string
  reply_to_id?: string
  mention_ids?: string[]
  attachments?: AttachmentDTO[]
  reactions?: ReactionSummary[]
  edited_at?: string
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
  client_msg_id?: string
  reply_to_id?: string
  mention_ids?: string[]
  attachment_ids?: string[]
}

export interface UpdateMessageRequest {
  content: string
}

export interface SyncMessagesResponse {
  room_id: string
  messages: MessageDTO[]
  latest_seq: number
  has_more: boolean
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
  online?: boolean
  created_at: string
}

export interface UpdateMeRequest {
  name?: string | null
  username?: string
  email?: string
}

export interface AuthResponse {
  access_token: string
  refresh_token?: string
  expires_in?: number
  user: UserDTO
}

export interface WSTicketResponse {
  ticket: string
  expires_in: number
}

export type RoomType = 'direct' | 'group'
export type RoomFilterType = 'all' | RoomType
export type RoomVisibility = 'private' | 'public'
export type RoomStatus = 'active' | 'frozen' | 'archived'
export type MemberRole = 'owner' | 'admin' | 'member'

export interface RoomMemberDTO {
  user_id: string
  role: MemberRole
  joined_at: string
  muted_until?: string
  banned_at?: string
  last_delivered_seq?: number
  last_read_seq?: number
  last_read_at?: string
}

export interface RoomDTO {
  id: string
  type: RoomType
  visibility?: RoomVisibility
  status?: RoomStatus
  name?: string
  description?: string
  last_seq?: number
  last_message_at?: string
  last_message?: MessageDTO
  unread_count?: number
  member_count?: number
  created_by?: string
  created_at: string
  frozen_at?: string
  archived_at?: string
  members?: RoomMemberDTO[]
}

export interface ReceiptPayload {
  room_id: string
  user_id: string
  last_delivered_seq: number
  last_read_seq: number
  unread_count: number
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
  role?: MemberRole
  muted_until?: string
  reason?: string
}

export interface TypingEventPayload {
  room_id: string
  user_id: string
  typing: boolean
  expires_at: string
}

export interface PresenceEventPayload {
  user_id: string
  online: boolean
  timestamp: string
}

export interface SenderProfile {
  id: string
  name: string
  avatarUrl?: string
}

export type RealtimeEvent =
  | { type: 'message.created'; payload: MessageDTO; timestamp: string }
  | { type: 'message.updated'; payload: MessageDTO; timestamp: string }
  | { type: 'message.deleted'; payload: { room_id: string; message_id: string }; timestamp: string }
  | { type: 'message.acked'; payload: { client_msg_id: string; message_id: string; room_id: string; seq: number }; timestamp: string }
  | { type: 'reaction.updated'; payload: { room_id: string; message_id: string; reactions: ReactionSummary[] }; timestamp: string }
  | { type: 'invite.received' | 'invite.accepted'; payload: InviteDTO; timestamp: string }
  | { type: 'member.joined' | 'member.left' | 'member.removed' | 'member.role_updated' | 'member.muted' | 'member.banned' | 'member.unbanned'; payload: MemberEventPayload; timestamp: string }
  | { type: 'room.updated'; payload: RoomDTO; timestamp: string }
  | { type: 'room.status_changed'; payload: { room_id: string; status: RoomStatus }; timestamp: string }
  | { type: 'typing.updated'; payload: TypingEventPayload; timestamp: string }
  | { type: 'presence.updated'; payload: PresenceEventPayload; timestamp: string }
  | { type: 'receipt.updated'; payload: ReceiptPayload; timestamp: string }
  | { type: 'sync.response'; payload: SyncMessagesResponse; timestamp: string }
  | { type: 'error'; payload: { code?: string; message: string; client_msg_id?: string }; timestamp: string }
