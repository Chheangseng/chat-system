<script setup lang="ts">
import type { ComponentPublicInstance } from 'vue'
import type { AttachmentDTO, ChatMessage, MessageDTO, ReactionSummary, SenderProfile } from '@/types/chat'
import { useVirtualizer } from '@tanstack/vue-virtual'
import { AlertTriangle, ArrowDown, Loader2, MessageSquare, RefreshCw } from 'lucide-vue-next'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Skeleton } from '@/components/ui/skeleton'
import { TooltipProvider } from '@/components/ui/tooltip'
import {
  useConversationMessages,
  useDeleteMessage,
  useSendMessage,
  useToggleReaction,
  useUpdateMessage,
} from '@/composables/useConversationMessages'
import MessageComposer from './MessageComposer.vue'
import MessageItem from './MessageItem.vue'

const TOP_LOAD_THRESHOLD_PX = 120
const BOTTOM_STICKY_THRESHOLD_PX = 100

const props = withDefaults(
  defineProps<{
    conversationId: string
    currentUserId: string
    participants?: Record<string, SenderProfile>
    pageSize?: number
    showComposer?: boolean
    composerDisabled?: boolean
    composerPlaceholder?: string
    canModerateDelete?: boolean
    typingNames?: string[]
    maxDeliveredSeq?: number
    maxReadSeq?: number
  }>(),
  {
    pageSize: 50,
    showComposer: true,
    composerDisabled: false,
    canModerateDelete: false,
    typingNames: () => [],
    maxDeliveredSeq: 0,
    maxReadSeq: 0,
  },
)

const emit = defineEmits<{
  'message-sent': [message: MessageDTO]
  'message-edited': [message: MessageDTO]
  'message-error': [error: Error]
  'delete-message': [messageId: string]
  'typing': [isTyping: boolean]
  'read-seq': [seq: number]
}>()

const {
  messages,
  latestSeq,
  isPending: isInitialLoading,
  isError,
  error,
  hasNextPage,
  isFetchingNextPage,
  fetchNextPage,
  refetch,
  appendIncomingMessage,
  updateMessageInCache,
  updateReactionsInCache,
  removeMessageFromCache,
} = useConversationMessages(() => props.conversationId, {
  pageSize: props.pageSize,
})

const sendMutation = useSendMessage(() => props.conversationId, () => props.currentUserId)
const updateMutation = useUpdateMessage(() => props.conversationId)
const deleteMutation = useDeleteMessage(() => props.conversationId)
const reactionMutation = useToggleReaction(() => props.conversationId)

const replyTarget = ref<ChatMessage | null>(null)
const scrollAreaRef = ref<InstanceType<typeof ScrollArea> | null>(null)
const isNearBottom = ref(true)
const unreadBelowCount = ref(0)
const isPrepending = ref(false)
const hasCompletedInitialScroll = ref(false)
let lastReportedReadSeq = 0

const messagesById = computed(() => {
  const map = new Map<string, ChatMessage>()
  for (const m of messages.value) {
    map.set(m.id, m)
  }
  return map
})

function getViewport(): HTMLElement | null {
  return scrollAreaRef.value?.viewportEl ?? null
}

const virtualizerOptions = computed(() => {
  const viewport = getViewport()
  return {
    count: messages.value.length,
    getScrollElement: () => viewport,
    estimateSize: () => 82,
    overscan: 10,
    getItemKey: (index: number) => messages.value[index]?.id ?? index,
  }
})

const virtualizer = useVirtualizer(virtualizerOptions)
const virtualRows = computed(() => virtualizer.value.getVirtualItems())
const totalSize = computed(() => virtualizer.value.getTotalSize())

function measureRowElement(el: Element | ComponentPublicInstance | null): void {
  if (!el) return
  const domEl = '$el' in el ? (el.$el as Element | null) : el
  if (domEl instanceof Element) {
    virtualizer.value.measureElement(domEl)
  }
}

function checkIsNearBottom(viewport: HTMLElement): boolean {
  return viewport.scrollHeight - viewport.scrollTop - viewport.clientHeight <= BOTTOM_STICKY_THRESHOLD_PX
}

function emitReadIfNeeded(): void {
  if (isNearBottom.value && latestSeq.value > lastReportedReadSeq) {
    lastReportedReadSeq = latestSeq.value
    emit('read-seq', latestSeq.value)
  }
}

function pinToBottomInstant(): void {
  const viewport = getViewport()
  if (!viewport) return
  viewport.scrollTop = viewport.scrollHeight
  isNearBottom.value = true
  unreadBelowCount.value = 0
  emitReadIfNeeded()
}

async function scrollToBottom(behavior: ScrollBehavior = 'smooth'): Promise<void> {
  await nextTick()
  const count = messages.value.length
  if (count > 0) {
    virtualizer.value.scrollToIndex(count - 1, {
      align: 'end',
      behavior: behavior === 'smooth' ? 'smooth' : 'auto',
    })
  }
  requestAnimationFrame(() => {
    const viewport = getViewport()
    if (!viewport) return
    if (behavior === 'auto') {
      pinToBottomInstant()
    }
    else {
      viewport.scrollTo({ top: viewport.scrollHeight, behavior: 'smooth' })
      isNearBottom.value = true
      unreadBelowCount.value = 0
      emitReadIfNeeded()
    }
  })
}

async function loadOlderMessages(): Promise<void> {
  if (isPrepending.value || !hasNextPage.value || isFetchingNextPage.value) return
  const viewport = getViewport()
  if (!viewport) return
  isPrepending.value = true
  const prevScrollHeight = viewport.scrollHeight
  const prevScrollTop = viewport.scrollTop
  try {
    await fetchNextPage()
    await nextTick()
    const heightDelta = viewport.scrollHeight - prevScrollHeight
    if (heightDelta > 0) {
      viewport.scrollTop = prevScrollTop + heightDelta
    }
  }
  finally {
    requestAnimationFrame(() => {
      isPrepending.value = false
    })
  }
}

function handleScroll(): void {
  const viewport = getViewport()
  if (!viewport || isPrepending.value || !hasCompletedInitialScroll.value) return
  const nearBottom = checkIsNearBottom(viewport)
  isNearBottom.value = nearBottom
  if (nearBottom) {
    unreadBelowCount.value = 0
    emitReadIfNeeded()
  }
  if (viewport.scrollTop <= TOP_LOAD_THRESHOLD_PX && hasNextPage.value && !isFetchingNextPage.value) {
    void loadOlderMessages()
  }
}

let boundViewport: HTMLElement | null = null
let resizeObserver: ResizeObserver | null = null

function cleanupViewportObservers(): void {
  if (boundViewport) {
    boundViewport.removeEventListener('scroll', handleScroll)
    boundViewport = null
  }
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
}

watch(
  () => scrollAreaRef.value?.viewportEl ?? null,
  (nextViewport) => {
    cleanupViewportObservers()
    if (!nextViewport) return
    boundViewport = nextViewport
    boundViewport.addEventListener('scroll', handleScroll, { passive: true })
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(() => {
        if (isNearBottom.value && !isPrepending.value && hasCompletedInitialScroll.value) {
          pinToBottomInstant()
        }
      })
      resizeObserver.observe(boundViewport)
    }
    if (messages.value.length > 0 && !hasCompletedInitialScroll.value) {
      hasCompletedInitialScroll.value = true
      void scrollToBottom('auto')
    }
  },
  { immediate: true },
)

onMounted(() => {
  if (messages.value.length > 0 && !hasCompletedInitialScroll.value && getViewport()) {
    hasCompletedInitialScroll.value = true
    void scrollToBottom('auto')
  }
})

onBeforeUnmount(cleanupViewportObservers)

watch(() => props.conversationId, () => {
  hasCompletedInitialScroll.value = false
  isNearBottom.value = true
  unreadBelowCount.value = 0
  replyTarget.value = null
  lastReportedReadSeq = 0
})

watch(totalSize, () => {
  if (isNearBottom.value && !isPrepending.value && hasCompletedInitialScroll.value) {
    requestAnimationFrame(() => {
      if (isNearBottom.value && !isPrepending.value) {
        pinToBottomInstant()
      }
    })
  }
}, { flush: 'post' })

watch(
  () => {
    const list = messages.value
    const latest = list[list.length - 1]
    return {
      length: list.length,
      latestId: latest?.id ?? null,
      latestStatus: latest?.status ?? null,
      latestSenderId: latest?.sender_id ?? null,
      latestSeq: latestSeq.value,
    }
  },
  (next, prev) => {
    if (next.length === 0) return
    if (!hasCompletedInitialScroll.value) {
      if (!getViewport()) return
      hasCompletedInitialScroll.value = true
      void scrollToBottom('auto')
      return
    }
    if (isPrepending.value || !next.latestId || next.latestId === prev?.latestId) {
      emitReadIfNeeded()
      return
    }
    const isOwnOutgoing = next.latestSenderId === props.currentUserId && next.latestStatus === 'sending'
    if (isNearBottom.value || isOwnOutgoing) {
      void scrollToBottom('smooth')
    }
    else {
      unreadBelowCount.value += Math.max(1, next.length - (prev?.length ?? 0))
    }
  },
  { flush: 'post' },
)

async function handleSendMessage(payload: { content: string; replyToId?: string; attachments?: AttachmentDTO[] }, retryClientId?: string): Promise<void> {
  try {
    const sent = await sendMutation.mutateAsync({ ...payload, retryClientId })
    emit('message-sent', sent)
  }
  catch (err) {
    emit('message-error', err instanceof Error ? err : new Error('Failed to send message'))
  }
}

function handleRetryMessage(message: ChatMessage): void {
  void handleSendMessage({ content: message.content, replyToId: message.reply_to_id, attachments: message.attachments }, message.clientId ?? message.id)
}

async function handleEditMessage(payload: { messageId: string; content: string }): Promise<void> {
  try {
    const updated = await updateMutation.mutateAsync(payload)
    emit('message-edited', updated)
  }
  catch (err) {
    emit('message-error', err instanceof Error ? err : new Error('Failed to edit message'))
  }
}

async function handleDeleteMessage(messageId: string): Promise<void> {
  try {
    await deleteMutation.mutateAsync({ messageId })
    emit('delete-message', messageId)
  }
  catch (err) {
    emit('message-error', err instanceof Error ? err : new Error('Failed to delete message'))
  }
}

async function handleReact(payload: { messageId: string; emoji: string; hasReacted: boolean }): Promise<void> {
  try {
    await reactionMutation.mutateAsync(payload)
  }
  catch (err) {
    emit('message-error', err instanceof Error ? err : new Error('Failed to update reaction'))
  }
}

function shouldShowAvatar(index: number): boolean {
  const current = messages.value[index]
  const next = messages.value[index + 1]
  return Boolean(current && (!next || next.sender_id !== current.sender_id))
}

function shouldShowSenderName(index: number): boolean {
  const current = messages.value[index]
  const prev = messages.value[index - 1]
  return Boolean(current && (!prev || prev.sender_id !== current.sender_id))
}

function replySnippetFor(msg: ChatMessage): string | undefined {
  if (!msg.reply_to_id) return undefined
  const target = messagesById.value.get(msg.reply_to_id)
  if (!target) return undefined
  return `${target.sender_name || 'Message'}: ${target.content.slice(0, 80)}`
}

defineExpose({
  latestSeq,
  appendIncomingMessage,
  updateMessage: updateMessageInCache,
  updateReactions: (messageId: string, reactions: ReactionSummary[]) => updateReactionsInCache(messageId, reactions),
  removeMessage: removeMessageFromCache,
  sendMessage: (content: string) => handleSendMessage({ content }),
  scrollToBottom,
})
</script>

<template>
  <TooltipProvider>
    <div class="relative flex h-full min-h-0 flex-col bg-background">
      <div
        v-if="isInitialLoading"
        class="flex flex-1 flex-col justify-end gap-4 overflow-hidden p-4"
        aria-busy="true"
      >
        <div
          v-for="n in 6"
          :key="n"
          class="flex items-end gap-2.5"
          :class="n % 2 === 0 ? 'justify-end' : 'justify-start'"
        >
          <Skeleton v-if="n % 2 !== 0" class="size-8 shrink-0 rounded-full" />
          <div class="flex flex-col gap-1.5" :class="n % 2 === 0 ? 'items-end' : 'items-start'">
            <Skeleton v-if="n % 2 !== 0" class="h-3 w-20" />
            <Skeleton class="h-11 rounded-2xl" :class="n % 3 === 0 ? 'w-64' : n % 2 === 0 ? 'w-48' : 'w-56'" />
          </div>
        </div>
      </div>

      <div
        v-else-if="isError"
        class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center"
        role="alert"
      >
        <div class="flex size-11 items-center justify-center rounded-full bg-destructive/10 text-destructive">
          <AlertTriangle class="size-5" />
        </div>
        <div class="space-y-1">
          <p class="text-sm font-semibold">Failed to load messages</p>
          <p class="max-w-sm text-xs text-muted-foreground">
            {{ error?.message ?? 'An unexpected error occurred while fetching conversation history.' }}
          </p>
        </div>
        <Button variant="outline" size="sm" @click="refetch()">
          <RefreshCw class="size-3.5" /> Retry
        </Button>
      </div>

      <div
        v-else-if="messages.length === 0"
        class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center"
      >
        <div class="flex size-11 items-center justify-center rounded-full bg-muted text-muted-foreground">
          <MessageSquare class="size-5" />
        </div>
        <div class="space-y-1">
          <p class="text-sm font-semibold">No messages yet</p>
          <p class="max-w-xs text-xs text-muted-foreground">
            Start the conversation by sending the first message below.
          </p>
        </div>
      </div>

      <div v-else class="relative min-h-0 flex-1">
        <ScrollArea
          ref="scrollAreaRef"
          class="h-full w-full"
          viewport-class="[&>div]:!flex [&>div]:min-h-full [&>div]:flex-col [&>div]:justify-end"
        >
          <div class="flex shrink-0 items-center justify-center py-3">
            <div v-if="isFetchingNextPage" class="inline-flex items-center gap-2 rounded-full bg-muted px-3 py-1 text-xs text-muted-foreground">
              <Loader2 class="size-3.5 animate-spin" />
              <span>Loading older messages…</span>
            </div>
            <Badge v-else-if="!hasNextPage" variant="secondary" class="text-[11px] font-normal text-muted-foreground">
              Beginning of conversation
            </Badge>
            <Button v-else variant="ghost" size="sm" class="text-xs text-muted-foreground" @click="loadOlderMessages">
              Load older messages
            </Button>
          </div>

          <div class="relative w-full shrink-0 pb-4" :style="{ height: `${totalSize}px` }">
            <div
              v-for="virtualRow in virtualRows"
              :key="String(virtualRow.key)"
              :ref="measureRowElement"
              :data-index="virtualRow.index"
              class="absolute top-0 left-0 w-full"
              :style="{ transform: `translateY(${virtualRow.start}px)` }"
            >
              <MessageItem
                v-if="messages[virtualRow.index]"
                :message="messages[virtualRow.index]!"
                :is-own="messages[virtualRow.index]!.sender_id === currentUserId"
                :current-user-id="currentUserId"
                :sender="participants?.[messages[virtualRow.index]!.sender_id]"
                :show-avatar="shouldShowAvatar(virtualRow.index)"
                :show-sender-name="shouldShowSenderName(virtualRow.index)"
                :can-edit="messages[virtualRow.index]!.sender_id === currentUserId && !composerDisabled"
                :can-delete="messages[virtualRow.index]!.sender_id === currentUserId || canModerateDelete"
                :reply-snippet="replySnippetFor(messages[virtualRow.index]!)"
                :is-delivered="Boolean(messages[virtualRow.index]!.seq && maxDeliveredSeq >= messages[virtualRow.index]!.seq!)"
                :is-read="Boolean(messages[virtualRow.index]!.seq && maxReadSeq >= messages[virtualRow.index]!.seq!)"
                @retry="handleRetryMessage"
                @edit="handleEditMessage"
                @delete="handleDeleteMessage"
                @reply="(m) => (replyTarget = m)"
                @react="handleReact"
              />
            </div>
          </div>
        </ScrollArea>

        <Transition
          enter-active-class="transition duration-150 ease-out"
          enter-from-class="translate-y-2 opacity-0"
          enter-to-class="translate-y-0 opacity-100"
          leave-active-class="transition duration-100 ease-in"
          leave-from-class="translate-y-0 opacity-100"
          leave-to-class="translate-y-2 opacity-0"
        >
          <div v-if="!isNearBottom" class="pointer-events-none absolute right-5 bottom-4 z-10 flex justify-end">
            <Button size="sm" variant="secondary" class="pointer-events-auto rounded-full border shadow-md" @click="scrollToBottom('smooth')">
              <ArrowDown class="size-3.5" />
              <span>Jump to latest</span>
              <Badge v-if="unreadBelowCount > 0" variant="default" class="ml-0.5 h-5 min-w-5 rounded-full px-1.5 text-[10px]">
                {{ unreadBelowCount > 99 ? '99+' : unreadBelowCount }}
              </Badge>
            </Button>
          </div>
        </Transition>
      </div>

      <!-- Typing indicator bar -->
      <div v-if="typingNames.length > 0" class="px-4 py-1 text-[11px] text-muted-foreground italic">
        {{ typingNames.join(', ') }} {{ typingNames.length === 1 ? 'is' : 'are' }} typing…
      </div>

      <MessageComposer
        v-if="showComposer"
        :room-id="conversationId"
        :disabled="!conversationId || composerDisabled"
        :is-sending="sendMutation.isPending.value"
        :placeholder="composerPlaceholder"
        :reply-to="replyTarget"
        @send="handleSendMessage"
        @cancel-reply="replyTarget = null"
        @typing="(t) => emit('typing', t)"
      />
    </div>
  </TooltipProvider>
</template>
