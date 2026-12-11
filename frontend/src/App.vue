<script setup lang="ts">
import type { RealtimeEvent } from '@/types/chat'
import { Wifi, WifiOff } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { getAuthToken, persistAuthToken } from '@/api/client'
import MessageList from '@/components/chat/MessageList.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useChatSocket } from '@/composables/useChatSocket'

const tokenInput = ref(getAuthToken() ?? '')
const conversationId = ref('')
const currentUserId = ref('')
const activeConversationId = ref('')
const activeUserId = ref('')
const lastError = ref<string | null>(null)

const messageListRef = ref<InstanceType<typeof MessageList> | null>(null)

const { status: wsStatus, connect, disconnect } = useChatSocket({
  onEvent: handleRealtimeEvent,
})

const isConnected = computed(() => Boolean(activeConversationId.value && activeUserId.value))

function handleRealtimeEvent(event: RealtimeEvent): void {
  const list = messageListRef.value
  if (!list) {
    return
  }

  if (event.type === 'message.created') {
    list.appendIncomingMessage(event.payload)
  }
  else if (event.type === 'message.deleted') {
    list.removeMessage(event.payload.message_id)
  }
  else if (event.type === 'error') {
    lastError.value = event.payload.message
  }
}

function handleJoinRoom(): void {
  lastError.value = null
  persistAuthToken(tokenInput.value.trim() || null)
  activeConversationId.value = conversationId.value.trim()
  activeUserId.value = currentUserId.value.trim()
  if (tokenInput.value.trim()) {
    connect()
  }
}

function handleDisconnect(): void {
  disconnect()
  activeConversationId.value = ''
}

watch(
  () => activeConversationId.value,
  (id) => {
    if (!id) {
      disconnect()
    }
  },
)
</script>

<template>
  <div class="flex h-screen flex-col bg-background text-foreground">
    <!-- Top Bar -->
    <header class="flex items-center justify-between border-b px-4 py-2.5">
      <div class="flex items-center gap-2.5">
        <h1 class="text-sm font-semibold tracking-tight">Chat System</h1>
        <Badge v-if="activeConversationId" variant="outline" class="font-mono text-[11px]">
          {{ activeConversationId.slice(0, 8) }}…
        </Badge>
      </div>

      <div class="flex items-center gap-2">
        <Badge
          :variant="wsStatus === 'connected' ? 'default' : 'secondary'"
          class="gap-1.5 text-[11px]"
        >
          <Wifi v-if="wsStatus === 'connected'" class="size-3" />
          <WifiOff v-else class="size-3" />
          WS: {{ wsStatus }}
        </Badge>
        <Button
          v-if="isConnected"
          variant="outline"
          size="sm"
          @click="handleDisconnect"
        >
          Switch Room
        </Button>
      </div>
    </header>

    <!-- Error banner -->
    <div
      v-if="lastError"
      class="flex items-center justify-between border-b bg-destructive/10 px-4 py-2 text-xs text-destructive"
    >
      <span>{{ lastError }}</span>
      <Button variant="ghost" size="sm" class="h-6 px-2 text-xs" @click="lastError = null">
        Dismiss
      </Button>
    </div>

    <!-- Connection Setup Form or Active Conversation -->
    <main class="min-h-0 flex-1">
      <MessageList
        v-if="isConnected"
        ref="messageListRef"
        :conversation-id="activeConversationId"
        :current-user-id="activeUserId"
        @message-error="(err) => (lastError = err.message)"
      />

      <div v-else class="flex h-full items-center justify-center p-6">
        <form
          class="w-full max-w-md space-y-4 rounded-xl border bg-card p-6 shadow-xs"
          @submit.prevent="handleJoinRoom"
        >
          <div class="space-y-1">
            <h2 class="text-base font-semibold">Connect to a Conversation</h2>
            <p class="text-xs text-muted-foreground">
              Enter your backend JWT token, Room UUID, and User UUID to load messages via
              <code class="rounded bg-muted px-1 py-0.5">/api/v1/rooms/:roomId/messages</code>
              and subscribe to <code class="rounded bg-muted px-1 py-0.5">/ws</code>.
            </p>
          </div>

          <div class="space-y-3">
            <label class="block space-y-1">
              <span class="text-xs font-medium">JWT Access Token</span>
              <input
                v-model="tokenInput"
                type="password"
                placeholder="eyJhbGciOi..."
                class="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px]"
                required
              />
            </label>

            <label class="block space-y-1">
              <span class="text-xs font-medium">Conversation / Room ID (UUID)</span>
              <input
                v-model="conversationId"
                type="text"
                placeholder="019..."
                class="flex h-9 w-full rounded-md border border-input bg-transparent px-3 font-mono text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px]"
                required
              />
            </label>

            <label class="block space-y-1">
              <span class="text-xs font-medium">Current User ID (UUID)</span>
              <input
                v-model="currentUserId"
                type="text"
                placeholder="019..."
                class="flex h-9 w-full rounded-md border border-input bg-transparent px-3 font-mono text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px]"
                required
              />
            </label>
          </div>

          <Button type="submit" class="w-full">
            Open Conversation
          </Button>
        </form>
      </div>
    </main>
  </div>
</template>
