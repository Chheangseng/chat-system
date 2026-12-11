<script setup lang="ts">
import type { ComponentPublicInstance } from 'vue'
import type { ChatMessage, MessageDTO, SenderProfile } from '@/types/chat'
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
  }>(),
  {
    pageSize: 50,
    showComposer: true,
  },
)

const emit = defineEmits<{
  'message-sent': [message: MessageDTO]
  'message-edited': [message: MessageDTO]
  'message-error': [error: Error]
  'delete-message': [messageId: string]
}>()

const {
  messages,
  isPending: isInitialLoading,
  isError,
  error,
  hasNextPage,
  isFetchingNextPage,
  fetchNextPage,
  refetch,
  appendIncomingMessage,
  updateMessageInCache,
  removeMessageFromCache,
} = useConversationMessages(() => props.conversationId, {
  pageSize: props.pageSize,
})

const sendMutation = useSendMessage(
  () => props.conversationId,
  () => props.currentUserId,
)

const updateMutation = useUpdateMessage(() => props.conversationId)
const deleteMutation = useDeleteMessage(() => props.conversationId)

const scrollAreaRef = ref<InstanceType<typeof ScrollArea> | null>(null)
const isNearBottom = ref(true)
const unreadBelowCount = ref(0)
const isPrepending = ref(false)
const hasCompletedInitialScroll = ref(false)

function getViewport(): HTMLElement | null {
  return scrollAreaRef.value?.viewportEl ?? null
}

const virtualizerOptions = computed(() => {
  const viewport = getViewport()
  return {
    count: messages.value.length,
    getScrollElement: () => viewport,
    estimateSize: () => 76,
    overscan: 10,
    getItemKey: (index: number) => messages.value[index]?.id ?? index,
  }
})

const virtualizer = useVirtualizer(virtualizerOptions)

const virtualRows = computed(() => virtualizer.value.getVirtualItems())
const totalSize = computed(() => virtualizer.value.getTotalSize())

function measureRowElement(el: Element | ComponentPublicInstance | null): void {
  if (!el) {
    return
  }
  const domEl = '$el' in el ? (el.$el as Element | null) : el
  if (domEl instanceof Element) {
    virtualizer.value.measureElement(domEl)
  }
}

function checkIsNearBottom(viewport: HTMLElement): boolean {
  const distanceFromBottom =
    viewport.scrollHeight - viewport.scrollTop - viewport.clientHeight
  return distanceFromBottom <= BOTTOM_STICKY_THRESHOLD_PX
}

function pinToBottomInstant(): void {
  const viewport = getViewport()
  if (!viewport) {
    return
  }
  viewport.scrollTop = viewport.scrollHeight
  isNearBottom.value = true
  unreadBelowCount.value = 0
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

  // Re-align after dynamic row measurements settle so the latest message sits flush at the bottom.
  requestAnimationFrame(() => {
    const viewport = getViewport()
    if (!viewport) {
      return
    }
    if (behavior === 'auto') {
      pinToBottomInstant()
    }
    else {
      viewport.scrollTo({ top: viewport.scrollHeight, behavior: 'smooth' })
      isNearBottom.value = true
      unreadBelowCount.value = 0
    }
  })
}

async function loadOlderMessages(): Promise<void> {
  if (isPrepending.value || !hasNextPage.value || isFetchingNextPage.value) {
    return
  }

  const viewport = getViewport()
  if (!viewport) {
    return
  }

  isPrepending.value = true
  const prevScrollHeight = viewport.scrollHeight
  const prevScrollTop = viewport.scrollTop

  try {
    await fetchNextPage()
    await nextTick()

    // Preserve the user's exact visual position after prepending older messages at the top.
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
  if (!viewport || isPrepending.value || !hasCompletedInitialScroll.value) {
    return
  }

  const nearBottom = checkIsNearBottom(viewport)
  isNearBottom.value = nearBottom
  if (nearBottom) {
    unreadBelowCount.value = 0
  }

  if (
    viewport.scrollTop <= TOP_LOAD_THRESHOLD_PX
    && hasNextPage.value
    && !isFetchingNextPage.value
  ) {
    void loadOlderMessages()
  }
}

// Bind scroll listener and ResizeObserver to Reka UI's ScrollAreaViewport.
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
    if (!nextViewport) {
      return
    }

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

onBeforeUnmount(() => {
  cleanupViewportObservers()
})

// Reset bottom-anchor state when switching conversations.
watch(
  () => props.conversationId,
  () => {
    hasCompletedInitialScroll.value = false
    isNearBottom.value = true
    unreadBelowCount.value = 0
  },
)

// Keep bottom pinned when dynamic row heights settle while the user is already at the bottom.
watch(
  totalSize,
  () => {
    if (isNearBottom.value && !isPrepending.value && hasCompletedInitialScroll.value) {
      requestAnimationFrame(() => {
        if (isNearBottom.value && !isPrepending.value) {
          pinToBottomInstant()
        }
      })
    }
  },
  { flush: 'post' },
)

// React to message list updates: initial jump to bottom & sticky auto-scroll on new tail messages.
watch(
  () => {
    const list = messages.value
    const latest = list[list.length - 1]
    return {
      length: list.length,
      latestId: latest?.id ?? null,
      latestStatus: latest?.status ?? null,
      latestSenderId: latest?.sender_id ?? null,
    }
  },
  (next, prev) => {
    if (next.length === 0) {
      return
    }

    // Initial conversation load: anchor immediately at the latest message at the bottom.
    if (!hasCompletedInitialScroll.value) {
      if (!getViewport()) {
        return
      }
      hasCompletedInitialScroll.value = true
      void scrollToBottom('auto')
      return
    }

    // Ignore prepend-only updates where the bottom-most message did not change.
    if (isPrepending.value || !next.latestId || next.latestId === prev?.latestId) {
      return
    }

    const isOwnOutgoing =
      next.latestSenderId === props.currentUserId && next.latestStatus === 'sending'

    if (isNearBottom.value || isOwnOutgoing) {
      void scrollToBottom('smooth')
    }
    else {
      const added = Math.max(1, next.length - (prev?.length ?? 0))
      unreadBelowCount.value += added
    }
  },
  { flush: 'post' },
)

async function handleSendMessage(content: string, retryClientId?: string): Promise<void> {
  try {
    const sent = await sendMutation.mutateAsync({ content, retryClientId })
    emit('message-sent', sent)
  }
  catch (err) {
    const normalized = err instanceof Error ? err : new Error('Failed to send message')
    emit('message-error', normalized)
  }
}

function handleRetryMessage(message: ChatMessage): void {
  void handleSendMessage(message.content, message.clientId ?? message.id)
}

async function handleEditMessage(payload: { messageId: string; content: string }): Promise<void> {
  try {
    const updated = await updateMutation.mutateAsync(payload)
    emit('message-edited', updated)
  }
  catch (err) {
    const normalized = err instanceof Error ? err : new Error('Failed to edit message')
    emit('message-error', normalized)
  }
}

async function handleDeleteMessage(messageId: string): Promise<void> {
  try {
    await deleteMutation.mutateAsync({ messageId })
    emit('delete-message', messageId)
  }
  catch (err) {
    const normalized = err instanceof Error ? err : new Error('Failed to delete message')
    emit('message-error', normalized)
  }
}

function shouldShowAvatar(index: number): boolean {
  const current = messages.value[index]
  const next = messages.value[index + 1]
  if (!current) {
    return false
  }
  return !next || next.sender_id !== current.sender_id
}

function shouldShowSenderName(index: number): boolean {
  const current = messages.value[index]
  const prev = messages.value[index - 1]
  if (!current) {
    return false
  }
  return !prev || prev.sender_id !== current.sender_id
}

defineExpose({
  appendIncomingMessage,
  updateMessage: updateMessageInCache,
  removeMessage: removeMessageFromCache,
  sendMessage: (content: string) => handleSendMessage(content),
  scrollToBottom,
})
</script>

<template>
  <TooltipProvider>
    <div class="relative flex h-full min-h-0 flex-col bg-background">
      <!-- Initial Loading State (bottom-aligned to match chat flow) -->
      <div
        v-if="isInitialLoading"
        class="flex flex-1 flex-col justify-end gap-4 overflow-hidden p-4"
        aria-busy="true"
        aria-label="Loading messages"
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
            <Skeleton
              class="h-11 rounded-2xl"
              :class="n % 3 === 0 ? 'w-64' : n % 2 === 0 ? 'w-48' : 'w-56'"
            />
          </div>
        </div>
      </div>

      <!-- Error State -->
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
          <RefreshCw class="size-3.5" />
          Retry
        </Button>
      </div>

      <!-- Empty State -->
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

      <!-- Virtualized Bottom-Anchored Message List -->
      <div v-else class="relative min-h-0 flex-1">
        <ScrollArea
          ref="scrollAreaRef"
          class="h-full w-full"
          viewport-class="[&>div]:!flex [&>div]:min-h-full [&>div]:flex-col [&>div]:justify-end"
        >
          <!-- Top History Status / Pagination Header -->
          <div class="flex shrink-0 items-center justify-center py-3">
            <div
              v-if="isFetchingNextPage"
              class="inline-flex items-center gap-2 rounded-full bg-muted px-3 py-1 text-xs text-muted-foreground"
            >
              <Loader2 class="size-3.5 animate-spin" />
              <span>Loading older messages…</span>
            </div>
            <Badge
              v-else-if="!hasNextPage"
              variant="secondary"
              class="text-[11px] font-normal text-muted-foreground"
            >
              Beginning of conversation
            </Badge>
            <Button
              v-else
              variant="ghost"
              size="sm"
              class="text-xs text-muted-foreground"
              @click="loadOlderMessages"
            >
              Load older messages
            </Button>
          </div>

          <!-- Virtualized Rows Container -->
          <div
            class="relative w-full shrink-0 pb-4"
            :style="{ height: `${totalSize}px` }"
          >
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
                :sender="participants?.[messages[virtualRow.index]!.sender_id]"
                :show-avatar="shouldShowAvatar(virtualRow.index)"
                :show-sender-name="shouldShowSenderName(virtualRow.index)"
                can-edit
                can-delete
                @retry="handleRetryMessage"
                @edit="handleEditMessage"
                @delete="handleDeleteMessage"
              />
            </div>
          </div>
        </ScrollArea>

        <!-- Floating "Jump to latest" Button -->
        <Transition
          enter-active-class="transition duration-150 ease-out"
          enter-from-class="translate-y-2 opacity-0"
          enter-to-class="translate-y-0 opacity-100"
          leave-active-class="transition duration-100 ease-in"
          leave-from-class="translate-y-0 opacity-100"
          leave-to-class="translate-y-2 opacity-0"
        >
          <div
            v-if="!isNearBottom"
            class="pointer-events-none absolute right-5 bottom-4 z-10 flex justify-end"
          >
            <Button
              size="sm"
              variant="secondary"
              class="pointer-events-auto rounded-full border shadow-md"
              @click="scrollToBottom('smooth')"
            >
              <ArrowDown class="size-3.5" />
              <span>Jump to latest</span>
              <Badge
                v-if="unreadBelowCount > 0"
                variant="default"
                class="ml-0.5 h-5 min-w-5 rounded-full px-1.5 text-[10px]"
              >
                {{ unreadBelowCount > 99 ? '99+' : unreadBelowCount }}
              </Badge>
            </Button>
          </div>
        </Transition>
      </div>

      <!-- Message Composer -->
      <MessageComposer
        v-if="showComposer"
        :disabled="!conversationId"
        :is-sending="sendMutation.isPending.value"
        @send="handleSendMessage"
      />
    </div>
  </TooltipProvider>
</template>
