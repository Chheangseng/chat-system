import type { CursorData } from '@/types/api'
import type { RoomDTO } from '@/types/chat'
import { apiRequest } from './client'

export interface FetchRoomsParams {
  before?: string
  limit?: number
  signal?: AbortSignal
}

export function fetchRooms(params: FetchRoomsParams = {}): Promise<CursorData<RoomDTO>> {
  return apiRequest<CursorData<RoomDTO>>('/rooms', {
    method: 'GET',
    query: {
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

export function createDirectRoom(targetUserId: string): Promise<RoomDTO> {
  return apiRequest<RoomDTO>('/rooms/direct', {
    method: 'POST',
    body: { target_user_id: targetUserId },
  })
}
