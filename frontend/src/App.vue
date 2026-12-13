<script setup lang="ts">
import type { RealtimeEvent, RoomFilterType } from '@/types/chat'
import { useQueryClient } from '@tanstack/vue-query'
import { Info, Loader2, MessageSquare, Search, Wifi, WifiOff } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { setUnauthorizedHandler } from '@/api/client'
import AuthView from '@/components/auth/AuthView.vue'
import ProfileDialog from '@/components/auth/ProfileDialog.vue'
import MessageList from '@/components/chat/MessageList.vue'
import MessageSearchBar from '@/components/chat/MessageSearchBar.vue'
import NewDirectDialog from '@/components/chat/NewDirectDialog.vue'
import NewGroupDialog from '@/components/chat/NewGroupDialog.vue'
import RoomDetailsPanel from '@/components/chat/RoomDetailsPanel.vue'
import RoomSidebar from '@/components/chat/RoomSidebar.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Toaster } from '@/components/ui/toast'
import { useAuth } from '@/composables/useAuth'
import { useChatSocket } from '@/composables/useChatSocket'
import { inviteKeys } from '@/composables/useInvites'
import { useRooms, roomKeys } from '@/composables/useRooms'
import { useToast } from '@/composables/useToast'
import { useUserDirectory } from '@/composables/useUsers'
import { ApiError } from '@/types/api'
import { errorMessage, roomLabel, userLabel } from '@/lib/users'

const { token, user, isAuthenticated, isRestoringSession, logout } = useAuth()
const { usersById } = useUserDirectory(isAuthenticated)
const { toast } = useToast()
const queryClient = useQueryClient()
const roomSearchQuery = ref('')
const roomTypeFilter = ref<RoomFilterType>('all')
const {
  rooms,
  isPending: isLoadingRooms,
  refetch: refetchRooms,
  hasNextPage: hasMoreRooms,
  isFetchingNextPage: isLoadingMoreRooms,
  fetchNextPage: fetchMoreRooms,
  removeRoomFromCache,
  createGroupMutation,
  createDirectMutation,
} = useRooms(isAuthenticated, roomSearchQuery, roomTypeFilter)

const selectedRoomId = ref('')
const lastError = ref<string | null>(null)
const messageListRef = ref<InstanceType<typeof MessageList> | null>(null)
const showDetails = ref(false)
const showMessageSearch = ref(false)
const showNewGroup = ref(false)
const showNewDirect = ref(false)
const showProfile = ref(false)

const selectedRoom = computed(
  () => rooms.value.find(r => r.id === selectedRoomId.value) ?? null,
)

function invalidateRoom(roomId: string): void {
  void queryClient.invalidateQueries({ queryKey: roomKeys.detail(roomId) })
  void queryClient.invalidateQueries({ queryKey: roomKeys.invites(roomId) })
}

/** The current user is no longer in this room (left or was removed). */
function handleRoomGone(roomId: string, message?: string): void {
  const wasSelected = selectedRoomId.value === roomId
  const label = rooms.value.find(r => r.id === roomId)
  removeRoomFromCache(roomId)
  if (wasSelected) {
    selectedRoomId.value = rooms.value.find(r => r.id !== roomId)?.id ?? ''
    showDetails.value = false
  }
  if (message) {
    toast({
      title: message,
      description: label ? roomLabel(label, user.value?.id, usersById.value) : undefined,
      variant: 'destructive',
    })
  }
}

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
  else if (event.type === 'invite.received') {
    void queryClient.invalidateQueries({ queryKey: inviteKeys.pending })
    toast({
      title: 'New invite',
      description: `${userLabel(event.payload.inviter_id, user.value, usersById.value)} invited you to a room.`,
    })
  }
  else if (event.type === 'invite.accepted') {
    invalidateRoom(event.payload.room_id)
    void refetchRooms()
  }
  else if (event.type === 'member.left') {
    invalidateRoom(event.payload.room_id)
  }
  else if (event.type === 'member.removed') {
    if (event.payload.user_id === user.value?.id) {
      handleRoomGone(event.payload.room_id, 'You were removed from a room')
    }
    else {
      invalidateRoom(event.payload.room_id)
    }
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
      roomSearchQuery.value = ''
      roomTypeFilter.value = 'all'
      showMessageSearch.value = false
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

async function handleCreateGroup(payload: { name: string, inviteeIds: string[] }): Promise<void> {
  try {
    const created = await createGroupMutation.mutateAsync(payload)
    selectedRoomId.value = created.id
    showNewGroup.value = false
    toast({
      title: 'Group created',
      description: payload.inviteeIds.length
        ? `${payload.inviteeIds.length} invite${payload.inviteeIds.length === 1 ? '' : 's'} sent.`
        : undefined,
    })
  }
  catch (err) {
    toast({ title: 'Could not create group', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function handleCreateDirect(payload: { targetUserId: string }): Promise<void> {
  try {
    const created = await createDirectMutation.mutateAsync(payload)
    selectedRoomId.value = created.id
    showNewDirect.value = false
    toast({ title: 'Direct message started', description: 'They\'ll get an invite to join.' })
  }
  catch (err) {
    if (err instanceof ApiError && err.status === 409) {
      const target = payload.targetUserId.toLowerCase()
      const existing = rooms.value.find(
        r => r.type === 'direct' && r.members?.some(m => m.user_id.toLowerCase() === target),
      )
      if (existing) {
        selectedRoomId.value = existing.id
        showNewDirect.value = false
        toast({ title: 'Opened your existing conversation' })
        return
      }
    }
    toast({ title: 'Could not start direct message', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

function handleInviteAccepted(roomId: string): void {
  selectedRoomId.value = roomId
  void refetchRooms()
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
          {{ roomLabel(selectedRoom, user.id, usersById) }}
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
          v-if="selectedRoomId"
          :variant="showMessageSearch ? 'secondary' : 'ghost'"
          size="icon-sm"
          aria-label="Search messages"
          :aria-pressed="showMessageSearch"
          @click="showMessageSearch = !showMessageSearch"
        >
          <Search class="size-4" />
        </Button>
        <Button
          v-if="selectedRoomId"
          :variant="showDetails ? 'secondary' : 'ghost'"
          size="icon-sm"
          aria-label="Room details"
          :aria-pressed="showDetails"
          @click="showDetails = !showDetails"
        >
          <Info class="size-4" />
        </Button>
      </div>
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
        v-model:search-query="roomSearchQuery"
        v-model:room-type="roomTypeFilter"
        :user="user"
        :rooms="rooms"
        :selected-room-id="selectedRoomId"
        :is-loading="isLoadingRooms"
        :has-more="hasMoreRooms"
        :is-loading-more="isLoadingMoreRooms"
        :users-by-id="usersById"
        @select="(id) => (selectedRoomId = id)"
        @new-group="showNewGroup = true"
        @new-direct="showNewDirect = true"
        @invite-accepted="handleInviteAccepted"
        @refresh="refetchRooms()"
        @load-more="fetchMoreRooms()"
        @edit-profile="showProfile = true"
        @logout="handleLogout"
      />

      <main class="flex min-w-0 flex-1 flex-col">
        <MessageSearchBar
          v-if="showMessageSearch && selectedRoomId"
          :room-id="selectedRoomId"
          :current-user="user"
          :users-by-id="usersById"
          @close="showMessageSearch = false"
        />
        <MessageList
          v-if="selectedRoomId"
          ref="messageListRef"
          class="min-h-0 flex-1"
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

      <RoomDetailsPanel
        v-if="showDetails && selectedRoomId"
        :room-id="selectedRoomId"
        :current-user="user"
        @close="showDetails = false"
        @left="(roomId) => handleRoomGone(roomId)"
      />
    </div>

    <NewGroupDialog
      v-model:open="showNewGroup"
      :is-pending="createGroupMutation.isPending.value"
      :current-user-id="user.id"
      @submit="handleCreateGroup"
    />
    <NewDirectDialog
      v-model:open="showNewDirect"
      :is-pending="createDirectMutation.isPending.value"
      :current-user-id="user.id"
      @submit="handleCreateDirect"
    />
    <ProfileDialog
      v-model:open="showProfile"
      :user="user"
    />
  </div>

  <ConfirmDialog />
  <Toaster />
</template>
