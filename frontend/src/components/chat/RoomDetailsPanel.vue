<script setup lang="ts">
import type { InviteDTO, InviteStatus, PublicUserDTO, RoomMemberDTO, UserDTO } from '@/types/chat'
import {
  Copy,
  Crown,
  Loader2,
  LogOut,
  RefreshCw,
  Search,
  Send,
  UserMinus,
  X,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Skeleton } from '@/components/ui/skeleton'
import { useConfirm } from '@/composables/useConfirm'
import { useRoomInvites } from '@/composables/useInvites'
import { useRoomDetail, useRooms } from '@/composables/useRooms'
import { useToast } from '@/composables/useToast'
import { useUserSearch } from '@/composables/useUsers'
import { errorMessage, isUuid, publicUserDisplayName, roomLabel, userLabel } from '@/lib/users'

const props = defineProps<{
  roomId: string
  currentUser: UserDTO
}>()

const emit = defineEmits<{
  close: []
  left: [roomId: string]
}>()

const { toast } = useToast()
const { confirm } = useConfirm()

const roomQuery = useRoomDetail(() => props.roomId)
const room = computed(() => roomQuery.data.value ?? null)

const members = computed<RoomMemberDTO[]>(() => {
  const list = [...(room.value?.members ?? [])]
  return list.sort((a, b) => {
    if (a.role !== b.role) {
      return a.role === 'owner' ? -1 : 1
    }
    return a.joined_at.localeCompare(b.joined_at)
  })
})

const myMembership = computed(() => members.value.find(m => m.user_id === props.currentUser.id))
const isOwner = computed(() => myMembership.value?.role === 'owner')
const isGroup = computed(() => room.value?.type === 'group')

const { leaveMutation, removeMemberMutation } = useRooms()
const invitesQuery = useRoomInvites(() => props.roomId, isOwner)
const {
  invites,
  hasNextPage: hasMoreInvites,
  isFetchingNextPage: isFetchingMoreInvites,
  fetchNextPage: fetchMoreInvites,
  createMutation,
  revokeMutation,
} = invitesQuery

const inviteeQuery = ref('')
watch(() => props.roomId, () => {
  inviteeQuery.value = ''
})

const {
  users: searchedUsers,
  usersById,
  isPending: isSearchingUsers,
} = useUserSearch(inviteeQuery, isOwner)

const inviteCandidates = computed<PublicUserDTO[]>(() => {
  if (!inviteeQuery.value.trim() || isUuid(inviteeQuery.value.trim())) {
    return []
  }
  const memberSet = new Set(members.value.map(m => m.user_id.toLowerCase()))
  return searchedUsers.value.filter(
    u => u.id.toLowerCase() !== props.currentUser.id.toLowerCase() && !memberSet.has(u.id.toLowerCase()),
  )
})

const inviteValidation = computed(() => {
  const value = inviteeQuery.value.trim()
  if (!value) {
    return null
  }
  if (!isUuid(value)) {
    return null
  }
  if (value.toLowerCase() === props.currentUser.id.toLowerCase()) {
    return 'You can\'t invite yourself.'
  }
  if (members.value.some(m => m.user_id.toLowerCase() === value.toLowerCase())) {
    return 'This user is already a member.'
  }
  return null
})

async function copyId(id: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(id)
    toast({ title: 'User ID copied', description: id })
  }
  catch {
    toast({ title: 'Could not copy', description: id, variant: 'destructive' })
  }
}

async function inviteUserById(id: string, displayName?: string): Promise<void> {
  try {
    await createMutation.mutateAsync({ inviteeId: id })
    inviteeQuery.value = ''
    toast({
      title: 'Invite sent',
      description: `${displayName ?? userLabel(id, props.currentUser, usersById.value)} was invited.`,
    })
  }
  catch (err) {
    toast({ title: 'Could not send invite', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function sendInvite(): Promise<void> {
  const value = inviteeQuery.value.trim()
  if (!value || !isUuid(value) || inviteValidation.value) {
    return
  }
  await inviteUserById(value)
}

async function revoke(invite: InviteDTO): Promise<void> {
  const ok = await confirm({
    title: 'Revoke invite?',
    description: `${userLabel(invite.invitee_id, props.currentUser, usersById.value)} will no longer be able to join with this invite.`,
    confirmLabel: 'Revoke',
    destructive: true,
  })
  if (!ok) {
    return
  }
  try {
    await revokeMutation.mutateAsync({ inviteId: invite.id })
    toast({ title: 'Invite revoked' })
  }
  catch (err) {
    toast({ title: 'Could not revoke invite', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function removeMember(member: RoomMemberDTO): Promise<void> {
  const ok = await confirm({
    title: 'Remove member?',
    description: `${userLabel(member.user_id, props.currentUser, usersById.value)} will be removed from this room.`,
    confirmLabel: 'Remove',
    destructive: true,
  })
  if (!ok) {
    return
  }
  try {
    await removeMemberMutation.mutateAsync({ roomId: props.roomId, userId: member.user_id })
    toast({ title: 'Member removed' })
  }
  catch (err) {
    toast({ title: 'Could not remove member', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function leave(): Promise<void> {
  const ok = await confirm({
    title: 'Leave room?',
    description: 'You will stop receiving messages from this room. You need a new invite to come back.',
    confirmLabel: 'Leave',
    destructive: true,
  })
  if (!ok) {
    return
  }
  const roomId = props.roomId
  try {
    await leaveMutation.mutateAsync({ roomId })
    toast({ title: 'You left the room' })
    emit('left', roomId)
  }
  catch (err) {
    toast({ title: 'Could not leave room', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

const statusVariant: Record<InviteStatus, 'default' | 'secondary' | 'destructive' | 'outline'> = {
  pending: 'default',
  accepted: 'secondary',
  declined: 'outline',
  revoked: 'destructive',
}

function formatDate(iso: string): string {
  const date = new Date(iso)
  return Number.isNaN(date.getTime())
    ? ''
    : new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(date)
}
</script>

<template>
  <aside class="flex h-full w-72 shrink-0 flex-col border-l bg-muted/20" aria-label="Room details">
    <div class="flex items-center justify-between border-b px-3 py-2.5">
      <span class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Room details</span>
      <div class="flex items-center gap-1">
        <Button variant="ghost" size="icon-sm" aria-label="Refresh room details" @click="roomQuery.refetch(); invitesQuery.invalidate()">
          <RefreshCw class="size-3.5" />
        </Button>
        <Button variant="ghost" size="icon-sm" aria-label="Close room details" @click="emit('close')">
          <X class="size-4" />
        </Button>
      </div>
    </div>

    <div v-if="roomQuery.isPending.value" class="space-y-2 p-3">
      <Skeleton v-for="n in 4" :key="n" class="h-9 w-full rounded-lg" />
    </div>

    <div v-else-if="roomQuery.isError.value || !room" class="space-y-2 p-4 text-center text-xs text-muted-foreground">
      <p>{{ errorMessage(roomQuery.error.value, 'Could not load room details.') }}</p>
      <Button size="sm" variant="outline" @click="roomQuery.refetch()">
        Retry
      </Button>
    </div>

    <ScrollArea v-else class="min-h-0 flex-1">
      <div class="space-y-5 p-3">
        <!-- Summary -->
        <section class="space-y-1">
          <p class="truncate text-sm font-semibold">
            {{ roomLabel(room, currentUser.id, usersById) }}
          </p>
          <div class="flex flex-wrap items-center gap-1.5 text-[11px] text-muted-foreground">
            <Badge variant="outline" class="text-[10px] capitalize">
              {{ room.type }}
            </Badge>
            <span>Created {{ formatDate(room.created_at) }}</span>
          </div>
          <button
            type="button"
            class="flex cursor-pointer items-center gap-1 font-mono text-[10px] text-muted-foreground hover:text-foreground"
            @click="copyId(room.id)"
          >
            <Copy class="size-3" /> {{ room.id }}
          </button>
        </section>

        <!-- Members -->
        <section class="space-y-1.5">
          <h3 class="text-xs font-semibold text-muted-foreground">
            Members ({{ members.length }})
          </h3>
          <ul class="space-y-1">
            <li
              v-for="member in members"
              :key="member.user_id"
              class="group flex items-center gap-2 rounded-md px-1.5 py-1 hover:bg-accent/60"
            >
              <Avatar class="size-6 border">
                <AvatarFallback class="text-[10px]">
                  {{ member.user_id === currentUser.id ? currentUser.username.slice(0, 2).toUpperCase() : member.user_id.slice(0, 2).toUpperCase() }}
                </AvatarFallback>
              </Avatar>
              <div class="min-w-0 flex-1">
                <p class="flex items-center gap-1 truncate text-xs font-medium">
                  {{ userLabel(member.user_id, currentUser, usersById) }}
                  <Crown v-if="member.role === 'owner'" class="size-3 text-amber-500" aria-label="Owner" />
                </p>
                <p class="text-[10px] text-muted-foreground">
                  Joined {{ formatDate(member.joined_at) }}
                </p>
              </div>
              <Button
                variant="ghost"
                size="icon-sm"
                class="opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
                aria-label="Copy user ID"
                @click="copyId(member.user_id)"
              >
                <Copy class="size-3.5" />
              </Button>
              <Button
                v-if="isOwner && isGroup && member.user_id !== currentUser.id"
                variant="ghost"
                size="icon-sm"
                class="text-destructive opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
                aria-label="Remove member"
                :disabled="removeMemberMutation.isPending.value"
                @click="removeMember(member)"
              >
                <UserMinus class="size-3.5" />
              </Button>
            </li>
          </ul>
        </section>

        <!-- Invites (owner only) -->
        <section v-if="isOwner" class="space-y-2">
          <h3 class="text-xs font-semibold text-muted-foreground">
            Invite someone
          </h3>
          <form class="space-y-1.5" @submit.prevent="sendInvite">
            <div class="flex gap-1.5">
              <div class="relative flex-1">
                <Search class="pointer-events-none absolute top-1/2 left-2 size-3 -translate-y-1/2 text-muted-foreground" />
                <Input
                  v-model="inviteeQuery"
                  class="h-8 pl-7 text-xs"
                  placeholder="Search user or paste ID…"
                />
              </div>
              <Button
                v-if="isUuid(inviteeQuery.trim())"
                type="submit"
                size="sm"
                :disabled="Boolean(inviteValidation) || createMutation.isPending.value"
                aria-label="Send invite"
              >
                <Loader2 v-if="createMutation.isPending.value" class="size-3.5 animate-spin" />
                <Send v-else class="size-3.5" />
              </Button>
            </div>
            <p v-if="inviteValidation" class="text-[11px] text-destructive">
              {{ inviteValidation }}
            </p>
            <div
              v-else-if="inviteeQuery.trim() && !isUuid(inviteeQuery.trim())"
              class="max-h-36 overflow-y-auto rounded-md border bg-background p-1"
            >
              <div v-if="isSearchingUsers" class="flex items-center justify-center py-2 text-[11px] text-muted-foreground">
                <Loader2 class="mr-1.5 size-3 animate-spin" /> Searching…
              </div>
              <p v-else-if="inviteCandidates.length === 0" class="p-2 text-center text-[11px] text-muted-foreground">
                No matching users found.
              </p>
              <ul v-else class="space-y-0.5">
                <li v-for="u in inviteCandidates" :key="u.id">
                  <button
                    type="button"
                    class="flex w-full cursor-pointer items-center justify-between gap-2 rounded px-2 py-1 text-left text-xs hover:bg-accent"
                    :disabled="createMutation.isPending.value"
                    @click="inviteUserById(u.id, publicUserDisplayName(u))"
                  >
                    <div class="min-w-0 flex-1">
                      <p class="truncate font-medium">{{ publicUserDisplayName(u) }}</p>
                      <p class="truncate text-[10px] text-muted-foreground">{{ u.email }}</p>
                    </div>
                    <Send class="size-3 shrink-0 text-muted-foreground" />
                  </button>
                </li>
              </ul>
            </div>
          </form>

          <h3 class="pt-1 text-xs font-semibold text-muted-foreground">
            Invites
          </h3>
          <div v-if="invitesQuery.isPending.value" class="space-y-1.5">
            <Skeleton v-for="n in 2" :key="n" class="h-8 w-full rounded-md" />
          </div>
          <p v-else-if="invites.length === 0" class="text-[11px] text-muted-foreground">
            No invites yet.
          </p>
          <ul v-else class="space-y-1">
            <li
              v-for="invite in invites"
              :key="invite.id"
              class="flex items-center gap-2 rounded-md border bg-background px-2 py-1.5"
            >
              <div class="min-w-0 flex-1">
                <p class="truncate text-xs">
                  {{ userLabel(invite.invitee_id, currentUser, usersById) }}
                </p>
                <p class="text-[10px] text-muted-foreground">
                  {{ formatDate(invite.created_at) }}
                </p>
              </div>
              <Badge :variant="statusVariant[invite.status]" class="text-[10px] capitalize">
                {{ invite.status }}
              </Badge>
              <Button
                v-if="invite.status === 'pending'"
                variant="ghost"
                size="sm"
                class="h-6 px-1.5 text-[11px] text-destructive"
                :disabled="revokeMutation.isPending.value"
                @click="revoke(invite)"
              >
                Revoke
              </Button>
            </li>
            <li v-if="hasMoreInvites">
              <Button
                variant="ghost"
                size="sm"
                class="h-7 w-full text-xs"
                :disabled="isFetchingMoreInvites"
                @click="fetchMoreInvites()"
              >
                <Loader2 v-if="isFetchingMoreInvites" class="size-3 animate-spin" />
                Load more invites
              </Button>
            </li>
          </ul>
        </section>
      </div>
    </ScrollArea>

    <div v-if="room" class="border-t p-3">
      <Button
        v-if="!isOwner"
        variant="outline"
        size="sm"
        class="w-full text-destructive"
        :disabled="leaveMutation.isPending.value"
        @click="leave"
      >
        <Loader2 v-if="leaveMutation.isPending.value" class="size-3.5 animate-spin" />
        <LogOut v-else class="size-3.5" />
        Leave room
      </Button>
      <p v-else class="text-center text-[11px] text-muted-foreground">
        You own this room, so you can't leave it.
      </p>
    </div>
  </aside>
</template>
