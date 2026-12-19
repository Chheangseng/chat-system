<script setup lang="ts">
import type { RealtimeEvent, RoomFilterType, RoomVisibility } from '@/types/chat'
import { useQueryClient } from '@tanstack/vue-query'
import { Info, Loader2, MessageSquare, Search, Wifi, WifiOff } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { setUnauthorizedHandler } from '@/api/client'
import AuthView from '@/components/auth/AuthView.vue'
import ProfileDialog from '@/components/auth/ProfileDialog.vue'
import DiscoverRoomsDialog from '@/components/chat/DiscoverRoomsDialog.vue'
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
import { roomKeys, useRooms } from '@/composables/useRooms'
import { useToast } from '@/composables/useToast'
import { useUserDirectory } from '@/composables/useUsers'
import { errorMessage, roomLabel, userLabel } from '@/lib/users'
import { ApiError } from '@/types/api'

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
  patchRoomInCache,
  removeRoomFromCache,
  createGroupMutation,
  createDirectMutation,
  joinMutation,
} = useRooms(isAuthenticated, roomSearchQuery, roomTypeFilter)

const selectedRoomId = ref('')
const lastError = ref<string | null>(null)
const messageListRef = ref<InstanceType<typeof MessageList> | null>(null)
const showDetails = ref(false)
const showMessageSearch = ref(false)
const showNewGroup = ref(false)
const showNewDirect = ref(false)
const showDiscover = ref(false)
const showProfile = ref(false)

// Ephemeral real-time state
const onlineUsers = ref<Record<string, boolean>>({})
const typingByRoom = ref<Record<string, Record<string, number>>>({})

const selectedRoom = computed(() => rooms.value.find(r => r.id === selectedRoomId.value) ?? null)
const joinedRoomIds = computed(() => new Set(rooms.value.map(r => r.id)))

const myRoomMember = computed(() =>
  selectedRoom.value?.members?.find(m => m.user_id === user.value?.id),
)
const canModerateDelete = computed(
  () => myRoomMember.value?.role === 'owner' || myRoomMember.value?.role === 'admin',
)
const composerDisabled = computed(() => {
  const s = selectedRoom.value?.status
  return s === 'frozen' || s === 'archived'
})
const composerPlaceholder = computed(() => {
  if (selectedRoom.value?.status === 'archived') return 'This room is archived (read-only)'
  if (selectedRoom.value?.status === 'frozen') return 'This room is frozen (read-only)'
  return undefined
})

const maxDeliveredSeq = computed(() => {
  let max = 0
  for (const m of selectedRoom.value?.members ?? []) {
    if (m.user_id !== user.value?.id && (m.last_delivered_seq ?? 0) > max) {
      max = m.last_delivered_seq!
    }
  }
  return max
})

const maxReadSeq = computed(() => {
  let max = 0
  for (const m of selectedRoom.value?.members ?? []) {
    if (m.user_id !== user.value?.id && (m.last_read_seq ?? 0) > max) {
      max = m.last_read_seq!
    }
  }
  return max
})

const typingNames = computed(() => {
  const map = typingByRoom.value[selectedRoomId.value]
  if (!map) return []
  const now = Date.now()
  return Object.entries(map)
    .filter(([uid, expiresAt]) => uid !== user.value?.id && expiresAt > now)
    .map(([uid]) => userLabel(uid, user.value, usersById.value))
})

// Seed online presence from user directory
watch(usersById, (dir) => {
  const next = { ...onlineUsers.value }
  for (const [id, u] of Object.entries(dir)) {
    if (u.online !== undefined && next[id] === undefined) {
      next[id] = u.online
    }
  }
  onlineUsers.value = next
}, { immediate: true })

function invalidateRoom(roomId: string): void {
  void queryClient.invalidateQueries({ queryKey: roomKeys.detail(roomId) })
  void queryClient.invalidateQueries({ queryKey: roomKeys.invites(roomId) })
}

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

const {
  status: wsStatus,
  connect,
  disconnect,
  sendTyping,
  sendReceipt,
  requestSync,
  subscribeRoom,
} = useChatSocket({
  onEvent: handleRealtimeEvent,
  onReconnect: () => {
    const rid = selectedRoomId.value
    const seq = messageListRef.value?.latestSeq ?? 0
    if (rid) {
      requestSync(rid, seq)
    }
    void refetchRooms()
  },
})

function handleRealtimeEvent(event: RealtimeEvent): void {
  const list = messageListRef.value
  switch (event.type) {
    case 'message.created':
      if (event.payload.room_id === selectedRoomId.value) {
        list?.appendIncomingMessage(event.payload)
        if (event.payload.seq && event.payload.sender_id !== user.value?.id) {
          sendReceipt(event.payload.room_id, 'delivered', event.payload.seq)
        }
      }
      else {
        patchRoomInCache(event.payload.room_id, r => ({
          ...r,
          unread_count: (r.unread_count ?? 0) + 1,
          last_seq: Math.max(r.last_seq ?? 0, event.payload.seq ?? 0),
        }))
      }
      break
    case 'message.updated':
      list?.updateMessage(event.payload.id, existing => ({ ...existing, ...event.payload, status: 'sent' }))
      break
    case 'message.deleted':
      list?.removeMessage(event.payload.message_id)
      break
    case 'reaction.updated':
      if (event.payload.room_id === selectedRoomId.value) {
        list?.updateReactions(event.payload.message_id, event.payload.reactions ?? [])
      }
      break
    case 'sync.response':
      if (event.payload.room_id === selectedRoomId.value) {
        for (const msg of event.payload.messages) {
          list?.appendIncomingMessage(msg)
        }
      }
      break
    case 'typing.updated': {
      const { room_id, user_id, typing, expires_at } = event.payload
      const current = { ...(typingByRoom.value[room_id] ?? {}) }
      if (typing) {
        current[user_id] = new Date(expires_at).getTime()
        setTimeout(() => {
          const latest = { ...(typingByRoom.value[room_id] ?? {}) }
          if ((latest[user_id] ?? 0) <= Date.now()) {
            delete latest[user_id]
            typingByRoom.value = { ...typingByRoom.value, [room_id]: latest }
          }
        }, 5200)
      }
      else {
        delete current[user_id]
      }
      typingByRoom.value = { ...typingByRoom.value, [room_id]: current }
      break
    }
    case 'presence.updated':
      onlineUsers.value = { ...onlineUsers.value, [event.payload.user_id]: event.payload.online }
      break
    case 'receipt.updated':
      patchRoomInCache(event.payload.room_id, (r) => {
        const nextMembers = r.members?.map(m =>
          m.user_id === event.payload.user_id
            ? { ...m, last_delivered_seq: event.payload.last_delivered_seq, last_read_seq: event.payload.last_read_seq }
            : m,
        )
        return {
          ...r,
          unread_count: event.payload.user_id === user.value?.id ? event.payload.unread_count : r.unread_count,
          members: nextMembers,
        }
      })
      break
    case 'room.updated':
      patchRoomInCache(event.payload.id, existing => ({ ...existing, ...event.payload }))
      break
    case 'room.status_changed':
      patchRoomInCache(event.payload.room_id, r => ({ ...r, status: event.payload.status }))
      break
    case 'invite.received':
      void queryClient.invalidateQueries({ queryKey: inviteKeys.pending })
      toast({
        title: 'New invite',
        description: `${userLabel(event.payload.inviter_id, user.value, usersById.value)} invited you to a room.`,
      })
      break
    case 'invite.accepted':
    case 'member.joined':
    case 'member.left':
    case 'member.role_updated':
    case 'member.muted':
    case 'member.unbanned':
      invalidateRoom(event.payload.room_id)
      if (event.type === 'invite.accepted') void refetchRooms()
      break
    case 'member.removed':
    case 'member.banned':
      if (event.payload.user_id === user.value?.id) {
        handleRoomGone(event.payload.room_id, event.type === 'member.banned' ? 'You were banned from a room' : 'You were removed from a room')
      }
      else {
        invalidateRoom(event.payload.room_id)
      }
      break
    case 'error':
      lastError.value = event.payload.message
      break
  }
}

watch(isAuthenticated, (authed) => {
  if (authed) {
    void connect()
  }
  else {
    disconnect()
    selectedRoomId.value = ''
    roomSearchQuery.value = ''
    roomTypeFilter.value = 'all'
    showMessageSearch.value = false
  }
}, { immediate: true })

watch(rooms, (list) => {
  if (!selectedRoomId.value && list.length > 0 && list[0]) {
    selectedRoomId.value = list[0].id
  }
}, { immediate: true })

async function handleCreateGroup(payload: { name: string; description?: string; visibility: RoomVisibility; inviteeIds: string[] }): Promise<void> {
  try {
    const created = await createGroupMutation.mutateAsync(payload)
    subscribeRoom(created.id)
    selectedRoomId.value = created.id
    showNewGroup.value = false
    toast({
      title: 'Group created',
      description: payload.inviteeIds.length ? `${payload.inviteeIds.length} invite${payload.inviteeIds.length === 1 ? '' : 's'} sent.` : undefined,
    })
  }
  catch (err) {
    toast({ title: 'Could not create group', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function handleJoinRoom(roomId: string): Promise<void> {
  try {
    await joinMutation.mutateAsync({ roomId })
    subscribeRoom(roomId)
    selectedRoomId.value = roomId
    showDiscover.value = false
    toast({ title: 'Joined room' })
  }
  catch (err) {
    toast({ title: 'Could not join room', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function handleCreateDirect(payload: { targetUserId: string }): Promise<void> {
  try {
    const created = await createDirectMutation.mutateAsync(payload)
    subscribeRoom(created.id)
    selectedRoomId.value = created.id
    showNewDirect.value = false
    toast({ title: 'Direct message started', description: 'They\'ll get an invite to join.' })
  }
  catch (err) {
    if (err instanceof ApiError && err.status === 409) {
      const target = payload.targetUserId.toLowerCase()
      const existing = rooms.value.find(r => r.type === 'direct' && r.members?.some(m => m.user_id.toLowerCase() === target))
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
  subscribeRoom(roomId)
  selectedRoomId.value = roomId
  void refetchRooms()
}

function handleReadSeq(seq: number): void {
  if (!selectedRoomId.value || seq <= 0) return
  sendReceipt(selectedRoomId.value, 'read', seq)
  patchRoomInCache(selectedRoomId.value, r => ({ ...r, unread_count: 0 }))
}

function handleLogout(): void {
  disconnect()
  logout()
}

let isHandlingUnauthorized = false
setUnauthorizedHandler((err) => {
  if (isHandlingUnauthorized || !token.value) return
  isHandlingUnauthorized = true
  disconnect()
  logout()
  toast({ title: 'Session expired', description: err.message || 'Please sign in again.', variant: 'destructive' })
  setTimeout(() => { isHandlingUnauthorized = false }, 500)
})

onBeforeUnmount(() => {
  setUnauthorizedHandler(null)
})
</script>

<template>
  <div v-if="isRestoringSession" class="flex h-screen items-center justify-center gap-2 text-sm text-muted-foreground">
    <Loader2 class="size-4 animate-spin" />
    <span>Restoring session…</span>
  </div>

  <AuthView v-else-if="!isAuthenticated || !user" />

  <div v-else class="flex h-screen flex-col bg-background text-foreground">
    <header class="flex items-center justify-between border-b px-4 py-2.5">
      <div class="flex items-center gap-2.5">
        <h1 class="text-sm font-semibold tracking-tight">Chat System</h1>
        <Badge v-if="selectedRoom" variant="outline" class="text-[11px]">
          {{ roomLabel(selectedRoom, user.id, usersById) }}
        </Badge>
      </div>

      <div class="flex items-center gap-2">
        <Badge :variant="wsStatus === 'connected' ? 'default' : 'secondary'" class="gap-1.5 text-[11px]">
          <Wifi v-if="wsStatus === 'connected'" class="size-3" />
          <WifiOff v-else class="size-3" />
          WS: {{ wsStatus }}
        </Badge>
        <Button v-if="selectedRoomId" :variant="showMessageSearch ? 'secondary' : 'ghost'" size="icon-sm" aria-label="Search messages" @click="showMessageSearch = !showMessageSearch">
          <Search class="size-4" />
        </Button>
        <Button v-if="selectedRoomId" :variant="showDetails ? 'secondary' : 'ghost'" size="icon-sm" aria-label="Room details" @click="showDetails = !showDetails">
          <Info class="size-4" />
        </Button>
      </div>
    </header>

    <div v-if="lastError" class="flex items-center justify-between border-b bg-destructive/10 px-4 py-2 text-xs text-destructive">
      <span>{{ lastError }}</span>
      <Button variant="ghost" size="sm" class="h-6 px-2 text-xs" @click="lastError = null">Dismiss</Button>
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
        @discover="showDiscover = true"
        @invite-accepted="handleInviteAccepted"
        @refresh="refetchRooms()"
        @load-more="fetchMoreRooms()"
        @edit-profile="showProfile = true"
        @logout="handleLogout"
      />

      <main class="flex min-w-0 flex-1 flex-col">
        <MessageSearchBar v-if="showMessageSearch && selectedRoomId" :room-id="selectedRoomId" :current-user="user" :users-by-id="usersById" @close="showMessageSearch = false" />
        <MessageList
          v-if="selectedRoomId"
          ref="messageListRef"
          class="min-h-0 flex-1"
          :conversation-id="selectedRoomId"
          :current-user-id="user.id"
          :composer-disabled="composerDisabled"
          :composer-placeholder="composerPlaceholder"
          :can-moderate-delete="canModerateDelete"
          :typing-names="typingNames"
          :max-delivered-seq="maxDeliveredSeq"
          :max-read-seq="maxReadSeq"
          @message-error="(err) => (lastError = err.message)"
          @typing="(t) => sendTyping(selectedRoomId, t)"
          @read-seq="handleReadSeq"
        />
        <div v-else class="flex h-full flex-col items-center justify-center gap-2 p-6 text-center text-muted-foreground">
          <MessageSquare class="size-8 opacity-40" />
          <p class="text-sm font-medium text-foreground">Select or create a room</p>
          <p class="text-xs">Choose a conversation from the sidebar or discover public rooms.</p>
        </div>
      </main>

      <RoomDetailsPanel
        v-if="showDetails && selectedRoomId"
        :room-id="selectedRoomId"
        :current-user="user"
        :online-users="onlineUsers"
        @close="showDetails = false"
        @left="(roomId) => handleRoomGone(roomId)"
      />
    </div>

    <NewGroupDialog v-model:open="showNewGroup" :is-pending="createGroupMutation.isPending.value" :current-user-id="user.id" @submit="handleCreateGroup" />
    <NewDirectDialog v-model:open="showNewDirect" :is-pending="createDirectMutation.isPending.value" :current-user-id="user.id" @submit="handleCreateDirect" />
    <DiscoverRoomsDialog v-model:open="showDiscover" :joined-room-ids="joinedRoomIds" :is-joining="joinMutation.isPending.value" @join="handleJoinRoom" @open-room="(id) => (selectedRoomId = id)" />
    <ProfileDialog v-model:open="showProfile" :user="user" />
  </div>

  <ConfirmDialog />
  <Toaster />
</template>
