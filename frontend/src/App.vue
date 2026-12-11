<script setup lang="ts">
import type { RealtimeEvent } from '@/types/chat'
import { Loader2, MessageSquare, Wifi, WifiOff } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { setUnauthorizedHandler } from '@/api/client'
import AuthView from '@/components/auth/AuthView.vue'
import MessageList from '@/components/chat/MessageList.vue'
import RoomSidebar from '@/components/chat/RoomSidebar.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Toaster } from '@/components/ui/toast'
import { useAuth } from '@/composables/useAuth'
import { useChatSocket } from '@/composables/useChatSocket'
import { useRooms } from '@/composables/useRooms'
import { useToast } from '@/composables/useToast'

const { token, user, isAuthenticated, isRestoringSession, logout } = useAuth()
const { toast } = useToast()
const {
  rooms,
  isPending: isLoadingRooms,
  refetch: refetchRooms,
  createGroupMutation,
} = useRooms(isAuthenticated)

const selectedRoomId = ref('')
const lastError = ref<string | null>(null)
const messageListRef = ref<InstanceType<typeof MessageList> | null>(null)

const selectedRoom = computed(
  () => rooms.value.find(r => r.id === selectedRoomId.value) ?? null,
)

const { status: wsStatus, connect, disconnect } = useChatSocket({
  onEvent: handleRealtimeEvent,
})

function handleRealtimeEvent(event: RealtimeEvent): void {
  const list = messageListRef.value
  if (event.type === 'message.created') {
    list?.appendIncomingMessage(event.payload)
  }
  else if (event.type === 'message.updated') {
    list?.updateMessage(event.payload.id, existing => ({
      ...existing,
      ...event.payload,
      status: 'sent',
    }))
  }
  else if (event.type === 'message.deleted') {
    list?.removeMessage(event.payload.message_id)
  }
  else if (event.type === 'invite.accepted' || event.type === 'member.left' || event.type === 'member.removed') {
    void refetchRooms()
  }
  else if (event.type === 'error') {
    lastError.value = event.payload.message
  }
}

watch(
  isAuthenticated,
  (authed) => {
    if (authed) {
      connect()
    }
    else {
      disconnect()
      selectedRoomId.value = ''
    }
  },
  { immediate: true },
)

watch(
  rooms,
  (list) => {
    if (!selectedRoomId.value && list.length > 0 && list[0]) {
      selectedRoomId.value = list[0].id
    }
  },
  { immediate: true },
)

async function handleCreateGroup(name: string): Promise<void> {
  lastError.value = null
  try {
    const created = await createGroupMutation.mutateAsync({ name })
    selectedRoomId.value = created.id
  }
  catch (err) {
    lastError.value = err instanceof Error ? err.message : 'Failed to create group'
  }
}

function handleLogout(): void {
  disconnect()
  logout()
}

let isHandlingUnauthorized = false

setUnauthorizedHandler((err) => {
  if (isHandlingUnauthorized || !token.value) {
    return
  }
  isHandlingUnauthorized = true
  disconnect()
  logout()
  toast({
    title: 'Session expired',
    description: err.message || 'Your session has expired. Please sign in again.',
    variant: 'destructive',
  })
  setTimeout(() => {
    isHandlingUnauthorized = false
  }, 500)
})

onBeforeUnmount(() => {
  setUnauthorizedHandler(null)
})
</script>

<template>
  <!-- Restoring existing JWT session -->
  <div
    v-if="isRestoringSession"
    class="flex h-screen items-center justify-center gap-2 text-sm text-muted-foreground"
  >
    <Loader2 class="size-4 animate-spin" />
    <span>Restoring session…</span>
  </div>

  <!-- Unauthenticated: Login / Register -->
  <AuthView v-else-if="!isAuthenticated || !user" />

  <!-- Authenticated Chat Workspace -->
  <div v-else class="flex h-screen flex-col bg-background text-foreground">
    <header class="flex items-center justify-between border-b px-4 py-2.5">
      <div class="flex items-center gap-2.5">
        <h1 class="text-sm font-semibold tracking-tight">Chat System</h1>
        <Badge v-if="selectedRoom" variant="outline" class="text-[11px]">
          {{ selectedRoom.name || `Room ${selectedRoom.id.slice(0, 6)}` }}
        </Badge>
      </div>

      <Badge
        :variant="wsStatus === 'connected' ? 'default' : 'secondary'"
        class="gap-1.5 text-[11px]"
      >
        <Wifi v-if="wsStatus === 'connected'" class="size-3" />
        <WifiOff v-else class="size-3" />
        WS: {{ wsStatus }}
      </Badge>
    </header>

    <div
      v-if="lastError"
      class="flex items-center justify-between border-b bg-destructive/10 px-4 py-2 text-xs text-destructive"
    >
      <span>{{ lastError }}</span>
      <Button variant="ghost" size="sm" class="h-6 px-2 text-xs" @click="lastError = null">
        Dismiss
      </Button>
    </div>

    <div class="flex min-h-0 flex-1">
      <RoomSidebar
        :user="user"
        :rooms="rooms"
        :selected-room-id="selectedRoomId"
        :is-loading="isLoadingRooms"
        :is-creating-group="createGroupMutation.isPending.value"
        @select="(id) => (selectedRoomId = id)"
        @create-group="handleCreateGroup"
        @refresh="refetchRooms()"
        @logout="handleLogout"
      />

      <main class="min-w-0 flex-1">
        <MessageList
          v-if="selectedRoomId"
          ref="messageListRef"
          :conversation-id="selectedRoomId"
          :current-user-id="user.id"
          @message-error="(err) => (lastError = err.message)"
        />
        <div
          v-else
          class="flex h-full flex-col items-center justify-center gap-2 p-6 text-center text-muted-foreground"
        >
          <MessageSquare class="size-8 opacity-40" />
          <p class="text-sm font-medium text-foreground">Select or create a room</p>
          <p class="text-xs">Choose a conversation from the sidebar to start messaging.</p>
        </div>
      </main>
    </div>
  </div>

  <Toaster />
</template>
