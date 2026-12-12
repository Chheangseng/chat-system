import type { CursorData } from '@/types/api'
import type { RoomDTO, RoomFilterType } from '@/types/chat'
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

export function createGroupRoom(payload: {
  name: string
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

export function leaveRoom(roomId: string): Promise<Record<string, boolean>> {
  return apiRequest<Record<string, boolean>>(`/rooms/${encodeURIComponent(roomId)}/leave`, {
    method: 'POST',
  })
}

export function removeMember(roomId: string, userId: string): Promise<Record<string, boolean>> {
  return apiRequest<Record<string, boolean>>(
    `/rooms/${encodeURIComponent(roomId)}/members/${encodeURIComponent(userId)}`,
    { method: 'DELETE' },
  )
}

export function createDirectRoom(targetUserId: string): Promise<RoomDTO> {
  return apiRequest<RoomDTO>('/rooms/direct', {
    method: 'POST',
    body: { target_user_id: targetUserId },
  })
}
