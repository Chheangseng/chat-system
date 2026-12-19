import type { CursorData } from '@/types/api'
import type {
  MessageDTO,
  ReactionSummary,
  SendMessageRequest,
  SyncMessagesResponse,
  UpdateMessageRequest,
} from '@/types/chat'
import { apiRequest } from './client'

export interface FetchMessagesParams {
  conversationId: string
  q?: string
  before?: string
  beforeSeq?: number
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
        before_seq: params.beforeSeq,
        limit: params.limit,
      },
      signal: params.signal,
    },
  )
}

export function syncMessages(
  conversationId: string,
  lastSeenSeq: number,
  limit = 100,
): Promise<SyncMessagesResponse> {
  return apiRequest<SyncMessagesResponse>(
    `/rooms/${encodeURIComponent(conversationId)}/messages/sync`,
    {
      method: 'GET',
      query: { last_seen_seq: lastSeenSeq, limit },
    },
  )
}

export interface SendMessageParams {
  conversationId: string
  content: string
  clientMsgId?: string
  replyToId?: string
  mentionIds?: string[]
  attachmentIds?: string[]
}

export function sendMessage(params: SendMessageParams): Promise<MessageDTO> {
  const payload: SendMessageRequest = {
    content: params.content,
    client_msg_id: params.clientMsgId,
    reply_to_id: params.replyToId,
    mention_ids: params.mentionIds,
    attachment_ids: params.attachmentIds,
  }
  const headers: Record<string, string> = {}
  if (params.clientMsgId) {
    headers['Idempotency-Key'] = params.clientMsgId
  }
  return apiRequest<MessageDTO>(
    `/rooms/${encodeURIComponent(params.conversationId)}/messages`,
    {
      method: 'POST',
      body: payload,
      headers,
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

export function addReaction(
  conversationId: string,
  messageId: string,
  emoji: string,
): Promise<{ reactions: ReactionSummary[] }> {
  return apiRequest<{ reactions: ReactionSummary[] }>(
    `/rooms/${encodeURIComponent(conversationId)}/messages/${encodeURIComponent(messageId)}/reactions`,
    {
      method: 'PUT',
      body: { emoji },
    },
  )
}

export function removeReaction(
  conversationId: string,
  messageId: string,
  emoji: string,
): Promise<{ reactions: ReactionSummary[] }> {
  return apiRequest<{ reactions: ReactionSummary[] }>(
    `/rooms/${encodeURIComponent(conversationId)}/messages/${encodeURIComponent(messageId)}/reactions/${encodeURIComponent(emoji)}`,
    {
      method: 'DELETE',
    },
  )
}
