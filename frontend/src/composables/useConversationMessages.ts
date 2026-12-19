import type { InfiniteData } from '@tanstack/vue-query'
import type { MaybeRefOrGetter } from 'vue'
import type { CursorData } from '@/types/api'
import type { AttachmentDTO, ChatMessage, MessageDTO, ReactionSummary } from '@/types/chat'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/vue-query'
import { computed, onScopeDispose, ref, toValue, watch } from 'vue'
import {
  addReaction,
  deleteMessage,
  fetchMessages,
  removeReaction,
  sendMessage,
  updateMessage,
} from '@/api/messages'

export type MessagesPage = CursorData<ChatMessage>
export type MessagesInfiniteData = InfiniteData<MessagesPage, string | undefined>

export const messageKeys = {
  all: ['messages'] as const,
  conversation: (conversationId: string) => ['messages', conversationId] as const,
  search: (conversationId: string, q: string) => ['messages', 'search', conversationId, q] as const,
}

export interface UseConversationMessagesOptions {
  pageSize?: number
  enabled?: MaybeRefOrGetter<boolean>
}

export function useConversationMessages(
  conversationId: MaybeRefOrGetter<string>,
  options: UseConversationMessagesOptions = {},
) {
  const queryClient = useQueryClient()
  const pageSize = options.pageSize ?? 50

  const queryKey = computed(() => messageKeys.conversation(toValue(conversationId)))
  const isEnabled = computed(() => {
    const id = toValue(conversationId)
    const customEnabled = options.enabled !== undefined ? toValue(options.enabled) : true
    return Boolean(id) && customEnabled
  })

  const query = useInfiniteQuery<
    MessagesPage,
    Error,
    MessagesInfiniteData,
    readonly ['messages', string],
    string | undefined
  >({
    queryKey,
    initialPageParam: undefined,
    enabled: isEnabled,
    queryFn: async ({ pageParam, signal }) => {
      const id = toValue(conversationId)
      const data = await fetchMessages({
        conversationId: id,
        before: pageParam,
        limit: pageSize,
        signal,
      })
      return {
        ...data,
        items: data.items.map(item => ({ ...item, status: 'sent' as const })),
      }
    },
    getNextPageParam: lastPage => (lastPage.hasMore ? lastPage.nextCursor : undefined),
    staleTime: 30_000,
    gcTime: 5 * 60_000,
  })

  // Backend returns each page newest-first (id DESC).
  // Reverse pages and items so UI renders oldest -> newest with strict deduplication by id.
  const messages = computed<ChatMessage[]>(() => {
    const pages = query.data.value?.pages
    if (!pages || pages.length === 0) {
      return []
    }

    const seen = new Set<string>()
    const ordered: ChatMessage[] = []

    for (let pageIdx = pages.length - 1; pageIdx >= 0; pageIdx--) {
      const page = pages[pageIdx]
      if (!page) {
        continue
      }
      for (let itemIdx = page.items.length - 1; itemIdx >= 0; itemIdx--) {
        const msg = page.items[itemIdx]
        if (!msg || seen.has(msg.id)) {
          continue
        }
        seen.add(msg.id)
        ordered.push(msg)
      }
    }

    return ordered
  })

  const latestSeq = computed<number>(() => {
    let max = 0
    for (const m of messages.value) {
      if (m.seq && m.seq > max) {
        max = m.seq
      }
    }
    return max
  })

  function appendIncomingMessage(incoming: ChatMessage): void {
    const id = toValue(conversationId)
    if (!id || incoming.room_id !== id) {
      return
    }

    const normalized: ChatMessage = {
      ...incoming,
      status: incoming.status ?? 'sent',
    }

    queryClient.setQueryData<MessagesInfiniteData>(
      messageKeys.conversation(id),
      (existing) => {
        if (!existing || existing.pages.length === 0) {
          return {
            pageParams: [undefined],
            pages: [{ items: [normalized], hasMore: false }],
          }
        }

        let replaced = false
        const updatedPages = existing.pages.map((page) => {
          const idx = page.items.findIndex(
            item =>
              item.id === normalized.id
              || (normalized.client_msg_id !== undefined && item.clientId === normalized.client_msg_id)
              || (normalized.clientId !== undefined && item.clientId === normalized.clientId),
          )
          if (idx === -1) {
            return page
          }
          replaced = true
          const nextItems = [...page.items]
          nextItems[idx] = { ...nextItems[idx], ...normalized }
          return { ...page, items: nextItems }
        })

        if (replaced) {
          return { ...existing, pages: updatedPages }
        }

        const [firstPage, ...restPages] = existing.pages
        if (!firstPage) {
          return existing
        }
        return {
          ...existing,
          pages: [{ ...firstPage, items: [normalized, ...firstPage.items] }, ...restPages],
        }
      },
    )
  }

  function updateMessageInCache(
    messageId: string,
    updater: (message: ChatMessage) => ChatMessage,
  ): void {
    const id = toValue(conversationId)
    if (!id) {
      return
    }

    queryClient.setQueryData<MessagesInfiniteData>(
      messageKeys.conversation(id),
      (existing) => {
        if (!existing) {
          return existing
        }
        return {
          ...existing,
          pages: existing.pages.map(page => ({
            ...page,
            items: page.items.map(item =>
              item.id === messageId || item.clientId === messageId ? updater(item) : item,
            ),
          })),
        }
      },
    )
  }

  function updateReactionsInCache(messageId: string, reactions: ReactionSummary[]): void {
    updateMessageInCache(messageId, item => ({ ...item, reactions }))
  }

  function removeMessageFromCache(messageId: string): void {
    const id = toValue(conversationId)
    if (!id) {
      return
    }

    queryClient.setQueryData<MessagesInfiniteData>(
      messageKeys.conversation(id),
      (existing) => {
        if (!existing) {
          return existing
        }
        return {
          ...existing,
          pages: existing.pages.map(page => ({
            ...page,
            items: page.items.filter(
              item => item.id !== messageId && item.clientId !== messageId,
            ),
          })),
        }
      },
    )
  }

  return {
    ...query,
    messages,
    latestSeq,
    appendIncomingMessage,
    updateMessageInCache,
    updateReactionsInCache,
    removeMessageFromCache,
  }
}

export interface SendMessageVariables {
  content: string
  retryClientId?: string
  replyToId?: string
  attachments?: AttachmentDTO[]
}

interface SendMessageContext {
  clientId: string
  targetConversationId: string
}

export function useSendMessage(
  conversationId: MaybeRefOrGetter<string>,
  currentUserId: MaybeRefOrGetter<string>,
) {
  const queryClient = useQueryClient()

  return useMutation<MessageDTO, Error, SendMessageVariables, SendMessageContext>({
    mutationFn: async ({ content, replyToId, attachments }, _ctx) => {
      const targetConversationId = toValue(conversationId)
      const clientMsgId = `c-${crypto.randomUUID()}`
      return sendMessage({
        conversationId: targetConversationId,
        content: content.trim(),
        clientMsgId,
        replyToId,
        attachmentIds: attachments?.map(a => a.id),
      })
    },
    onMutate: async ({ content, retryClientId, replyToId, attachments }) => {
      const targetConversationId = toValue(conversationId)
      const senderId = toValue(currentUserId)
      const queryKey = messageKeys.conversation(targetConversationId)

      await queryClient.cancelQueries({ queryKey })

      const clientId = retryClientId ?? `optimistic-${crypto.randomUUID()}`
      const optimisticMessage: ChatMessage = {
        id: clientId,
        clientId,
        room_id: targetConversationId,
        sender_id: senderId,
        content: content.trim(),
        reply_to_id: replyToId,
        attachments,
        created_at: new Date().toISOString(),
        status: 'sending',
      }

      queryClient.setQueryData<MessagesInfiniteData>(queryKey, (existing) => {
        if (!existing || existing.pages.length === 0) {
          return {
            pageParams: [undefined],
            pages: [{ items: [optimisticMessage], hasMore: false }],
          }
        }

        if (retryClientId) {
          return {
            ...existing,
            pages: existing.pages.map(page => ({
              ...page,
              items: page.items.map(item =>
                item.clientId === retryClientId || item.id === retryClientId
                  ? { ...item, status: 'sending' as const }
                  : item,
              ),
            })),
          }
        }

        const [firstPage, ...restPages] = existing.pages
        if (!firstPage) {
          return existing
        }
        return {
          ...existing,
          pages: [
            { ...firstPage, items: [optimisticMessage, ...firstPage.items] },
            ...restPages,
          ],
        }
      })

      return { clientId, targetConversationId }
    },
    onSuccess: (confirmed, _variables, context) => {
      if (!context) {
        return
      }
      const queryKey = messageKeys.conversation(context.targetConversationId)
      const confirmedMsg: ChatMessage = {
        ...confirmed,
        status: 'sent',
      }

      queryClient.setQueryData<MessagesInfiniteData>(queryKey, (existing) => {
        if (!existing) {
          return {
            pageParams: [undefined],
            pages: [{ items: [confirmedMsg], hasMore: false }],
          }
        }

        const alreadyHasServerId = existing.pages.some(page =>
          page.items.some(item => item.id === confirmedMsg.id),
        )

        return {
          ...existing,
          pages: existing.pages.map(page => ({
            ...page,
            items: page.items.flatMap((item) => {
              if (item.clientId === context.clientId || item.id === context.clientId) {
                return alreadyHasServerId ? [] : [confirmedMsg]
              }
              return [item]
            }),
          })),
        }
      })
    },
    onError: (_error, _variables, context) => {
      if (!context) {
        return
      }
      const queryKey = messageKeys.conversation(context.targetConversationId)
      queryClient.setQueryData<MessagesInfiniteData>(queryKey, (existing) => {
        if (!existing) {
          return existing
        }
        return {
          ...existing,
          pages: existing.pages.map(page => ({
            ...page,
            items: page.items.map(item =>
              item.clientId === context.clientId || item.id === context.clientId
                ? { ...item, status: 'failed' as const }
                : item,
            ),
          })),
        }
      })
    },
  })
}

export function useUpdateMessage(conversationId: MaybeRefOrGetter<string>) {
  const queryClient = useQueryClient()

  return useMutation<
    MessageDTO,
    Error,
    { messageId: string; content: string },
    { previousData: MessagesInfiniteData | undefined; targetConversationId: string }
  >({
    mutationFn: ({ messageId, content }) =>
      updateMessage({
        conversationId: toValue(conversationId),
        messageId,
        content: content.trim(),
      }),
    onMutate: async ({ messageId, content }) => {
      const targetConversationId = toValue(conversationId)
      const queryKey = messageKeys.conversation(targetConversationId)
      await queryClient.cancelQueries({ queryKey })

      const previousData = queryClient.getQueryData<MessagesInfiniteData>(queryKey)
      const trimmed = content.trim()
      const now = new Date().toISOString()

      queryClient.setQueryData<MessagesInfiniteData>(queryKey, (existing) => {
        if (!existing) {
          return existing
        }
        return {
          ...existing,
          pages: existing.pages.map(page => ({
            ...page,
            items: page.items.map(item =>
              item.id === messageId
                ? { ...item, content: trimmed, edited_at: now, updated_at: now }
                : item,
            ),
          })),
        }
      })

      return { previousData, targetConversationId }
    },
    onSuccess: (updated, _variables, context) => {
      if (!context) {
        return
      }
      const queryKey = messageKeys.conversation(context.targetConversationId)
      queryClient.setQueryData<MessagesInfiniteData>(queryKey, (existing) => {
        if (!existing) {
          return existing
        }
        return {
          ...existing,
          pages: existing.pages.map(page => ({
            ...page,
            items: page.items.map(item =>
              item.id === updated.id
                ? { ...item, ...updated, status: 'sent' as const }
                : item,
            ),
          })),
        }
      })
    },
    onError: (_error, _variables, context) => {
      if (!context) {
        return
      }
      const queryKey = messageKeys.conversation(context.targetConversationId)
      if (context.previousData !== undefined) {
        queryClient.setQueryData(queryKey, context.previousData)
      }
    },
  })
}

export function useDeleteMessage(conversationId: MaybeRefOrGetter<string>) {
  const queryClient = useQueryClient()

  return useMutation<{ deleted: boolean }, Error, { messageId: string }>({
    mutationFn: ({ messageId }) =>
      deleteMessage({
        conversationId: toValue(conversationId),
        messageId,
      }),
    onSuccess: (_data, { messageId }) => {
      const id = toValue(conversationId)
      queryClient.setQueryData<MessagesInfiniteData>(
        messageKeys.conversation(id),
        (existing) => {
          if (!existing) {
            return existing
          }
          return {
            ...existing,
            pages: existing.pages.map(page => ({
              ...page,
              items: page.items.filter(item => item.id !== messageId),
            })),
          }
        },
      )
    },
  })
}

export function useToggleReaction(conversationId: MaybeRefOrGetter<string>) {
  const queryClient = useQueryClient()

  return useMutation<
    { reactions: ReactionSummary[] },
    Error,
    { messageId: string; emoji: string; hasReacted: boolean }
  >({
    mutationFn: ({ messageId, emoji, hasReacted }) =>
      hasReacted
        ? removeReaction(toValue(conversationId), messageId, emoji)
        : addReaction(toValue(conversationId), messageId, emoji),
    onSuccess: (res, { messageId }) => {
      const id = toValue(conversationId)
      queryClient.setQueryData<MessagesInfiniteData>(
        messageKeys.conversation(id),
        (existing) => {
          if (!existing) {
            return existing
          }
          return {
            ...existing,
            pages: existing.pages.map(page => ({
              ...page,
              items: page.items.map(item =>
                item.id === messageId ? { ...item, reactions: res.reactions ?? [] } : item,
              ),
            })),
          }
        },
      )
    },
  })
}

export function useMessageSearch(
  conversationId: MaybeRefOrGetter<string>,
  searchQuery: MaybeRefOrGetter<string>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const debouncedQuery = ref(toValue(searchQuery).trim())
  let timer: ReturnType<typeof setTimeout> | null = null

  watch(
    () => toValue(searchQuery),
    (val) => {
      if (timer) {
        clearTimeout(timer)
      }
      timer = setTimeout(() => {
        debouncedQuery.value = val.trim()
      }, 200)
    },
  )

  onScopeDispose(() => {
    if (timer) {
      clearTimeout(timer)
    }
  })

  const query = useInfiniteQuery<CursorData<MessageDTO>, Error>({
    queryKey: computed(() => messageKeys.search(toValue(conversationId), debouncedQuery.value)),
    initialPageParam: undefined as string | undefined,
    enabled: computed(
      () =>
        Boolean(toValue(conversationId))
        && Boolean(toValue(enabled))
        && Boolean(debouncedQuery.value),
    ),
    queryFn: ({ pageParam, signal }) =>
      fetchMessages({
        conversationId: toValue(conversationId),
        q: debouncedQuery.value,
        before: typeof pageParam === 'string' ? pageParam : undefined,
        limit: 25,
        signal,
      }),
    getNextPageParam: lastPage => (lastPage.hasMore ? lastPage.nextCursor : undefined),
    staleTime: 30_000,
  })

  const results = computed<MessageDTO[]>(() => {
    const pages = query.data.value?.pages ?? []
    const seen = new Set<string>()
    const out: MessageDTO[] = []
    for (const page of pages) {
      for (const item of page.items) {
        if (!seen.has(item.id)) {
          seen.add(item.id)
          out.push(item)
        }
      }
    }
    return out
  })

  return {
    results,
    debouncedQuery,
    isPending: query.isPending,
    isFetching: query.isFetching,
    isError: query.isError,
    error: query.error,
    hasNextPage: query.hasNextPage,
    isFetchingNextPage: query.isFetchingNextPage,
    fetchNextPage: query.fetchNextPage,
  }
}
