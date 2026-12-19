import type { CursorData } from '@/types/api'
import type {
  MemberRole,
  ReceiptPayload,
  RoomDTO,
  RoomFilterType,
  RoomMemberDTO,
  RoomStatus,
  RoomVisibility,
} from '@/types/chat'
import { apiRequest } from './client'

export interface FetchRoomsParams {
  q?: string
  type?: RoomFilterType
  before?: string
  limit?: number
  signal?: AbortSignal
}

export function fetchRooms(params: FetchRoomsParams = {}): Promise<CursorData<RoomDTO>> {
  return apiRequest<CursorData<RoomDTO>>('/rooms', {
    method: 'GET',
    query: {
      q: params.q,
      type: params.type,
      before: params.before,
      limit: params.limit,
    },
    signal: params.signal,
  })
}

export function discoverPublicRooms(params: { q?: string; before?: string; limit?: number; signal?: AbortSignal } = {}): Promise<CursorData<RoomDTO>> {
  return apiRequest<CursorData<RoomDTO>>('/rooms/discover', {
    method: 'GET',
    query: { q: params.q, before: params.before, limit: params.limit },
    signal: params.signal,
  })
}

export function createGroupRoom(payload: {
  name: string
  description?: string
  visibility?: RoomVisibility
  invitee_ids?: string[]
}): Promise<RoomDTO> {
  return apiRequest<RoomDTO>('/rooms/group', {
    method: 'POST',
    body: payload,
  })
}

export function fetchRoom(roomId: string, signal?: AbortSignal): Promise<RoomDTO> {
  return apiRequest<RoomDTO>(`/rooms/${encodeURIComponent(roomId)}`, {
    method: 'GET',
    signal,
  })
}

export function updateRoom(
  roomId: string,
  payload: { name?: string; description?: string | null; visibility?: RoomVisibility },
): Promise<RoomDTO> {
  return apiRequest<RoomDTO>(`/rooms/${encodeURIComponent(roomId)}`, {
    method: 'PATCH',
    body: payload,
  })
}

export function updateRoomStatus(roomId: string, status: RoomStatus): Promise<RoomDTO> {
  return apiRequest<RoomDTO>(`/rooms/${encodeURIComponent(roomId)}/status`, {
    method: 'PATCH',
    body: { status },
  })
}

export function joinRoom(roomId: string): Promise<RoomDTO> {
  return apiRequest<RoomDTO>(`/rooms/${encodeURIComponent(roomId)}/join`, {
    method: 'POST',
  })
}

export function leaveRoom(roomId: string): Promise<Record<string, boolean>> {
  return apiRequest<Record<string, boolean>>(`/rooms/${encodeURIComponent(roomId)}/leave`, {
    method: 'POST',
  })
}

export function updateMemberRole(roomId: string, userId: string, role: MemberRole): Promise<RoomMemberDTO> {
  return apiRequest<RoomMemberDTO>(
    `/rooms/${encodeURIComponent(roomId)}/members/${encodeURIComponent(userId)}/role`,
    { method: 'PATCH', body: { role } },
  )
}

export function muteMember(roomId: string, userId: string, durationSeconds: number): Promise<RoomMemberDTO> {
  return apiRequest<RoomMemberDTO>(
    `/rooms/${encodeURIComponent(roomId)}/members/${encodeURIComponent(userId)}/mute`,
    { method: 'POST', body: { duration_seconds: durationSeconds } },
  )
}

export function banMember(roomId: string, userId: string, reason?: string): Promise<Record<string, boolean>> {
  return apiRequest<Record<string, boolean>>(
    `/rooms/${encodeURIComponent(roomId)}/members/${encodeURIComponent(userId)}/ban`,
    { method: 'POST', body: reason ? { reason } : {} },
  )
}

export function unbanMember(roomId: string, userId: string): Promise<Record<string, boolean>> {
  return apiRequest<Record<string, boolean>>(
    `/rooms/${encodeURIComponent(roomId)}/members/${encodeURIComponent(userId)}/unban`,
    { method: 'POST' },
  )
}

export function removeMember(roomId: string, userId: string): Promise<Record<string, boolean>> {
  return apiRequest<Record<string, boolean>>(
    `/rooms/${encodeURIComponent(roomId)}/members/${encodeURIComponent(userId)}`,
    { method: 'DELETE' },
  )
}

export function markDelivered(roomId: string, seq: number): Promise<ReceiptPayload> {
  return apiRequest<ReceiptPayload>(`/rooms/${encodeURIComponent(roomId)}/receipts/delivered`, {
    method: 'POST',
    body: { seq },
  })
}

export function markRead(roomId: string, seq: number): Promise<ReceiptPayload> {
  return apiRequest<ReceiptPayload>(`/rooms/${encodeURIComponent(roomId)}/receipts/read`, {
    method: 'POST',
    body: { seq },
  })
}

export function createDirectRoom(targetUserId: string): Promise<RoomDTO> {
  return apiRequest<RoomDTO>('/rooms/direct', {
    method: 'POST',
    body: { target_user_id: targetUserId },
  })
}
