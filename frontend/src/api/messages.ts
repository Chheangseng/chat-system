import type { CursorData } from '@/types/api'
import type { MessageDTO, SendMessageRequest, UpdateMessageRequest } from '@/types/chat'
import { apiRequest } from './client'

export interface FetchMessagesParams {
  conversationId: string
  q?: string
  before?: string
  limit?: number
  signal?: AbortSignal
}

export function fetchMessages(params: FetchMessagesParams): Promise<CursorData<MessageDTO>> {
  return apiRequest<CursorData<MessageDTO>>(
    `/rooms/${encodeURIComponent(params.conversationId)}/messages`,
    {
      method: 'GET',
      query: {
        q: params.q,
        before: params.before,
        limit: params.limit,
      },
      signal: params.signal,
    },
  )
}

export interface SendMessageParams {
  conversationId: string
  content: string
}

export function sendMessage(params: SendMessageParams): Promise<MessageDTO> {
  const payload: SendMessageRequest = { content: params.content }
  return apiRequest<MessageDTO>(
    `/rooms/${encodeURIComponent(params.conversationId)}/messages`,
    {
      method: 'POST',
      body: payload,
    },
  )
}

export interface UpdateMessageParams {
  conversationId: string
  messageId: string
  content: string
}

export function updateMessage(params: UpdateMessageParams): Promise<MessageDTO> {
  const payload: UpdateMessageRequest = { content: params.content }
  return apiRequest<MessageDTO>(
    `/rooms/${encodeURIComponent(params.conversationId)}/messages/${encodeURIComponent(params.messageId)}`,
    {
      method: 'PATCH',
      body: payload,
    },
  )
}

export interface DeleteMessageParams {
  conversationId: string
  messageId: string
}

export function deleteMessage(params: DeleteMessageParams): Promise<{ deleted: boolean }> {
  return apiRequest<{ deleted: boolean }>(
    `/rooms/${encodeURIComponent(params.conversationId)}/messages/${encodeURIComponent(params.messageId)}`,
    {
      method: 'DELETE',
    },
  )
}
