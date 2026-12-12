import type { CursorData } from '@/types/api'
import type { InviteDTO } from '@/types/chat'
import { apiRequest } from './client'

export interface CursorParams {
  before?: string
  limit?: number
  signal?: AbortSignal
}

export function fetchPendingInvites(params: CursorParams = {}): Promise<CursorData<InviteDTO>> {
  return apiRequest<CursorData<InviteDTO>>('/invites/pending', {
    method: 'GET',
    query: { before: params.before, limit: params.limit },
    signal: params.signal,
  })
}

export function fetchRoomInvites(roomId: string, params: CursorParams = {}): Promise<CursorData<InviteDTO>> {
  return apiRequest<CursorData<InviteDTO>>(`/rooms/${encodeURIComponent(roomId)}/invites`, {
    method: 'GET',
    query: { before: params.before, limit: params.limit },
    signal: params.signal,
  })
}

export function createInvite(roomId: string, inviteeId: string): Promise<InviteDTO> {
  return apiRequest<InviteDTO>(`/rooms/${encodeURIComponent(roomId)}/invites`, {
    method: 'POST',
    body: { invitee_id: inviteeId },
  })
}

function inviteAction(inviteId: string, action: 'accept' | 'decline' | 'revoke'): Promise<InviteDTO> {
  return apiRequest<InviteDTO>(`/invites/${encodeURIComponent(inviteId)}/${action}`, {
    method: 'POST',
  })
}

export function acceptInvite(inviteId: string): Promise<InviteDTO> {
  return inviteAction(inviteId, 'accept')
}

export function declineInvite(inviteId: string): Promise<InviteDTO> {
  return inviteAction(inviteId, 'decline')
}

export function revokeInvite(inviteId: string): Promise<InviteDTO> {
  return inviteAction(inviteId, 'revoke')
}
