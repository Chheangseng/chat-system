import type { CursorData } from '@/types/api'
import type { PublicUserDTO } from '@/types/chat'
import { apiRequest } from './client'

export interface FetchUsersParams {
  before?: string
  limit?: number
  q?: string
  signal?: AbortSignal
}

export function fetchUsers(params: FetchUsersParams = {}): Promise<CursorData<PublicUserDTO>> {
  return apiRequest<CursorData<PublicUserDTO>>('/users', {
    method: 'GET',
    query: {
      before: params.before,
      limit: params.limit,
      q: params.q?.trim() || undefined,
    },
    signal: params.signal,
  })
}
