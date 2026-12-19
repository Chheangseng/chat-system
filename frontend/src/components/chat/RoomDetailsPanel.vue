<script setup lang="ts">
import type { InviteDTO, InviteStatus, MemberRole, PublicUserDTO, RoomMemberDTO, RoomStatus, RoomVisibility, UserDTO } from '@/types/chat'
import {
  Archive,
  Ban,
  Copy,
  Crown,
  Globe,
  Loader2,
  Lock,
  LogOut,
  RefreshCw,
  Search,
  Send,
  Shield,
  Snowflake,
  UserMinus,
  VolumeX,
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
  onlineUsers?: Record<string, boolean>
}>()

const emit = defineEmits<{
  close: []
  left: [roomId: string]
}>()

const { toast } = useToast()
const { confirm } = useConfirm()

const roomQuery = useRoomDetail(() => props.roomId)
const room = computed(() => roomQuery.data.value ?? null)

const roleOrder: Record<MemberRole, number> = { owner: 0, admin: 1, member: 2 }

const members = computed<RoomMemberDTO[]>(() => {
  const list = [...(room.value?.members ?? [])]
  return list.sort((a, b) => {
    const diff = roleOrder[a.role] - roleOrder[b.role]
    return diff !== 0 ? diff : a.joined_at.localeCompare(b.joined_at)
  })
})

const myMembership = computed(() => members.value.find(m => m.user_id === props.currentUser.id))
const isOwner = computed(() => myMembership.value?.role === 'owner')
const isAdmin = computed(() => myMembership.value?.role === 'owner' || myMembership.value?.role === 'admin')
const isGroup = computed(() => room.value?.type === 'group')
const isArchived = computed(() => room.value?.status === 'archived')

const {
  leaveMutation,
  removeMemberMutation,
  updateRoomMutation,
  updateStatusMutation,
  updateRoleMutation,
  muteMemberMutation,
  banMemberMutation,
} = useRooms()

const invitesQuery = useRoomInvites(() => props.roomId, isAdmin)
const {
  invites,
  hasNextPage: hasMoreInvites,
  isFetchingNextPage: isFetchingMoreInvites,
  fetchNextPage: fetchMoreInvites,
  createMutation,
  revokeMutation,
} = invitesQuery

const editName = ref('')
const editDesc = ref('')
const editVisibility = ref<RoomVisibility>('private')
const showEditSettings = ref(false)

watch(room, (r) => {
  if (r) {
    editName.value = r.name ?? ''
    editDesc.value = r.description ?? ''
    editVisibility.value = r.visibility ?? 'private'
  }
}, { immediate: true })

const inviteeQuery = ref('')
watch(() => props.roomId, () => {
  inviteeQuery.value = ''
  showEditSettings.value = false
})

const { users: searchedUsers, usersById, isPending: isSearchingUsers } = useUserSearch(inviteeQuery, isAdmin)

const inviteCandidates = computed<PublicUserDTO[]>(() => {
  if (!inviteeQuery.value.trim() || isUuid(inviteeQuery.value.trim())) return []
  const memberSet = new Set(members.value.map(m => m.user_id.toLowerCase()))
  return searchedUsers.value.filter(
    u => u.id.toLowerCase() !== props.currentUser.id.toLowerCase() && !memberSet.has(u.id.toLowerCase()),
  )
})

const inviteValidation = computed(() => {
  const value = inviteeQuery.value.trim()
  if (!value || !isUuid(value)) return null
  if (value.toLowerCase() === props.currentUser.id.toLowerCase()) return 'You can\'t invite yourself.'
  if (members.value.some(m => m.user_id.toLowerCase() === value.toLowerCase())) return 'This user is already a member.'
  return null
})

function isMuted(member: RoomMemberDTO): boolean {
  return Boolean(member.muted_until && new Date(member.muted_until).getTime() > Date.now())
}

function canModerateTarget(member: RoomMemberDTO): boolean {
  if (!isAdmin.value || !isGroup.value || isArchived.value) return false
  if (member.user_id === props.currentUser.id || member.role === 'owner') return false
  if (myMembership.value?.role === 'owner') return true
  return member.role === 'member'
}

async function saveSettings(): Promise<void> {
  if (!room.value) return
  try {
    await updateRoomMutation.mutateAsync({
      roomId: room.value.id,
      name: editName.value.trim() || undefined,
      // Explicit null clears description (demonstrates three-state PATCH!).
      description: editDesc.value.trim() === '' ? null : editDesc.value.trim(),
      visibility: isGroup.value ? editVisibility.value : undefined,
    })
    showEditSettings.value = false
    toast({ title: 'Room settings updated' })
  }
  catch (err) {
    toast({ title: 'Could not update room', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function changeStatus(status: RoomStatus): Promise<void> {
  if (!room.value) return
  if (status === 'archived') {
    const ok = await confirm({
      title: 'Archive room?',
      description: 'Archived rooms become permanently read-only.',
      confirmLabel: 'Archive',
      destructive: true,
    })
    if (!ok) return
  }
  try {
    await updateStatusMutation.mutateAsync({ roomId: room.value.id, status })
    toast({ title: `Room marked ${status}` })
  }
  catch (err) {
    toast({ title: 'Status update failed', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function setMemberRole(member: RoomMemberDTO, role: MemberRole): Promise<void> {
  try {
    await updateRoleMutation.mutateAsync({ roomId: props.roomId, userId: member.user_id, role })
    toast({ title: `Updated role to ${role}` })
  }
  catch (err) {
    toast({ title: 'Could not update role', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function toggleMute(member: RoomMemberDTO): Promise<void> {
  const seconds = isMuted(member) ? 0 : 3600
  try {
    await muteMemberMutation.mutateAsync({ roomId: props.roomId, userId: member.user_id, durationSeconds: seconds })
    toast({ title: seconds > 0 ? 'Member muted for 1h' : 'Member unmuted' })
  }
  catch (err) {
    toast({ title: 'Could not update mute', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function ban(member: RoomMemberDTO): Promise<void> {
  const ok = await confirm({
    title: 'Ban member?',
    description: `${userLabel(member.user_id, props.currentUser, usersById.value)} will be removed and blocked from rejoining.`,
    confirmLabel: 'Ban',
    destructive: true,
  })
  if (!ok) return
  try {
    await banMemberMutation.mutateAsync({ roomId: props.roomId, userId: member.user_id })
    toast({ title: 'Member banned' })
  }
  catch (err) {
    toast({ title: 'Could not ban member', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function copyId(id: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(id)
    toast({ title: 'ID copied', description: id })
  }
  catch {
    toast({ title: 'Could not copy', description: id, variant: 'destructive' })
  }
}

async function inviteUserById(id: string, displayName?: string): Promise<void> {
  try {
    await createMutation.mutateAsync({ inviteeId: id })
    inviteeQuery.value = ''
    toast({ title: 'Invite sent', description: `${displayName ?? userLabel(id, props.currentUser, usersById.value)} was invited.` })
  }
  catch (err) {
    toast({ title: 'Could not send invite', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
}

async function sendInvite(): Promise<void> {
  const value = inviteeQuery.value.trim()
  if (!value || !isUuid(value) || inviteValidation.value) return
  await inviteUserById(value)
}

async function revoke(invite: InviteDTO): Promise<void> {
  const ok = await confirm({
    title: 'Revoke invite?',
    description: `${userLabel(invite.invitee_id, props.currentUser, usersById.value)} will no longer be able to join with this invite.`,
    confirmLabel: 'Revoke',
    destructive: true,
  })
  if (!ok) return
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
  if (!ok) return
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
    description: 'You will stop receiving messages from this room.',
    confirmLabel: 'Leave',
    destructive: true,
  })
  if (!ok) return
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
  return Number.isNaN(date.getTime()) ? '' : new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(date)
}
</script>

<template>
  <aside class="flex h-full w-80 shrink-0 flex-col border-l bg-muted/20" aria-label="Room details">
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
      <Button size="sm" variant="outline" @click="roomQuery.refetch()">Retry</Button>
    </div>

    <ScrollArea v-else class="min-h-0 flex-1">
      <div class="space-y-5 p-3">
        <!-- Summary -->
        <section class="space-y-2">
          <div class="flex items-start justify-between gap-2">
            <p class="truncate text-sm font-semibold">{{ roomLabel(room, currentUser.id, usersById) }}</p>
            <Button v-if="isAdmin && isGroup && !isArchived" variant="ghost" size="sm" class="h-6 px-2 text-[11px]" @click="showEditSettings = !showEditSettings">
              {{ showEditSettings ? 'Cancel' : 'Edit' }}
            </Button>
          </div>
          <p v-if="room.description && !showEditSettings" class="text-xs text-muted-foreground">{{ room.description }}</p>
          <div class="flex flex-wrap items-center gap-1.5 text-[11px] text-muted-foreground">
            <Badge variant="outline" class="text-[10px] capitalize">{{ room.type }}</Badge>
            <Badge v-if="isGroup" variant="outline" class="gap-1 text-[10px] capitalize">
              <Globe v-if="room.visibility === 'public'" class="size-2.5" />
              <Lock v-else class="size-2.5" />
              {{ room.visibility || 'private' }}
            </Badge>
            <Badge v-if="room.status && room.status !== 'active'" :variant="room.status === 'archived' ? 'destructive' : 'secondary'" class="gap-1 text-[10px] capitalize">
              <Snowflake v-if="room.status === 'frozen'" class="size-2.5" />
              <Archive v-else class="size-2.5" />
              {{ room.status }}
            </Badge>
          </div>

          <!-- Edit settings form -->
          <form v-if="showEditSettings" class="space-y-2 rounded-md border bg-background p-2.5" @submit.prevent="saveSettings">
            <Input v-model="editName" class="h-8 text-xs" placeholder="Room name" maxlength="100" />
            <Input v-model="editDesc" class="h-8 text-xs" placeholder="Description (leave blank to clear)" maxlength="500" />
            <div class="grid grid-cols-2 gap-1">
              <button
                type="button"
                class="cursor-pointer rounded border px-2 py-1 text-[11px]"
                :class="editVisibility === 'private' ? 'border-primary bg-primary/10 text-primary' : 'text-muted-foreground'"
                @click="editVisibility = 'private'"
              >
                Private
              </button>
              <button
                type="button"
                class="cursor-pointer rounded border px-2 py-1 text-[11px]"
                :class="editVisibility === 'public' ? 'border-primary bg-primary/10 text-primary' : 'text-muted-foreground'"
                @click="editVisibility = 'public'"
              >
                Public
              </button>
            </div>
            <Button type="submit" size="sm" class="h-7 w-full text-xs" :disabled="updateRoomMutation.isPending.value">
              Save changes
            </Button>
          </form>

          <!-- Lifecycle controls -->
          <div v-if="isAdmin && isGroup && !isArchived" class="flex flex-wrap gap-1.5 pt-1">
            <Button
              v-if="room.status !== 'frozen'"
              variant="outline"
              size="sm"
              class="h-7 text-[11px]"
              :disabled="updateStatusMutation.isPending.value"
              @click="changeStatus('frozen')"
            >
              <Snowflake class="size-3" /> Freeze
            </Button>
            <Button
              v-else
              variant="outline"
              size="sm"
              class="h-7 text-[11px]"
              :disabled="updateStatusMutation.isPending.value"
              @click="changeStatus('active')"
            >
              Unfreeze
            </Button>
            <Button
              v-if="isOwner"
              variant="outline"
              size="sm"
              class="h-7 text-[11px] text-destructive"
              :disabled="updateStatusMutation.isPending.value"
              @click="changeStatus('archived')"
            >
              <Archive class="size-3" /> Archive
            </Button>
          </div>
          <button type="button" class="flex cursor-pointer items-center gap-1 font-mono text-[10px] text-muted-foreground hover:text-foreground" @click="copyId(room.id)">
            <Copy class="size-3" /> {{ room.id }}
          </button>
        </section>

        <!-- Members -->
        <section class="space-y-1.5">
          <h3 class="text-xs font-semibold text-muted-foreground">Members ({{ members.length }})</h3>
          <ul class="space-y-1">
            <li
              v-for="member in members"
              :key="member.user_id"
              class="group space-y-1 rounded-md px-1.5 py-1.5 hover:bg-accent/60"
            >
              <div class="flex items-center gap-2">
                <div class="relative">
                  <Avatar class="size-6 border">
                    <AvatarFallback class="text-[10px]">
                      {{ member.user_id === currentUser.id ? currentUser.username.slice(0, 2).toUpperCase() : member.user_id.slice(0, 2).toUpperCase() }}
                    </AvatarFallback>
                  </Avatar>
                  <span
                    class="absolute -right-0.5 -bottom-0.5 size-2 rounded-full border border-background"
                    :class="onlineUsers?.[member.user_id] ? 'bg-emerald-500' : 'bg-muted-foreground/40'"
                  />
                </div>
                <div class="min-w-0 flex-1">
                  <p class="flex items-center gap-1 truncate text-xs font-medium">
                    {{ userLabel(member.user_id, currentUser, usersById) }}
                    <Crown v-if="member.role === 'owner'" class="size-3 text-amber-500" aria-label="Owner" />
                    <Shield v-else-if="member.role === 'admin'" class="size-3 text-sky-500" aria-label="Admin" />
                    <VolumeX v-if="isMuted(member)" class="size-3 text-destructive" aria-label="Muted" />
                  </p>
                  <p class="text-[10px] text-muted-foreground capitalize">{{ member.role }} · Joined {{ formatDate(member.joined_at) }}</p>
                </div>
              </div>
              <div v-if="canModerateTarget(member)" class="flex flex-wrap gap-1 pl-8">
                <Button v-if="isOwner && member.role === 'member'" variant="outline" size="sm" class="h-5 px-1.5 text-[10px]" @click="setMemberRole(member, 'admin')">
                  Promote
                </Button>
                <Button v-if="isOwner && member.role === 'admin'" variant="outline" size="sm" class="h-5 px-1.5 text-[10px]" @click="setMemberRole(member, 'member')">
                  Demote
                </Button>
                <Button v-if="isOwner" variant="outline" size="sm" class="h-5 px-1.5 text-[10px]" @click="setMemberRole(member, 'owner')">
                  Make Owner
                </Button>
                <Button variant="outline" size="sm" class="h-5 px-1.5 text-[10px]" @click="toggleMute(member)">
                  {{ isMuted(member) ? 'Unmute' : 'Mute' }}
                </Button>
                <Button variant="outline" size="sm" class="h-5 px-1.5 text-[10px] text-destructive" @click="removeMember(member)">
                  <UserMinus class="size-2.5" /> Kick
                </Button>
                <Button variant="outline" size="sm" class="h-5 px-1.5 text-[10px] text-destructive" @click="ban(member)">
                  <Ban class="size-2.5" /> Ban
                </Button>
              </div>
            </li>
          </ul>
        </section>

        <!-- Invites (owner/admin) -->
        <section v-if="isAdmin && !isArchived" class="space-y-2">
          <h3 class="text-xs font-semibold text-muted-foreground">Invite someone</h3>
          <form class="space-y-1.5" @submit.prevent="sendInvite">
            <div class="flex gap-1.5">
              <div class="relative flex-1">
                <Search class="pointer-events-none absolute top-1/2 left-2 size-3 -translate-y-1/2 text-muted-foreground" />
                <Input v-model="inviteeQuery" class="h-8 pl-7 text-xs" placeholder="Search user or paste ID…" />
              </div>
              <Button v-if="isUuid(inviteeQuery.trim())" type="submit" size="sm" :disabled="Boolean(inviteValidation) || createMutation.isPending.value">
                <Loader2 v-if="createMutation.isPending.value" class="size-3.5 animate-spin" />
                <Send v-else class="size-3.5" />
              </Button>
            </div>
            <p v-if="inviteValidation" class="text-[11px] text-destructive">{{ inviteValidation }}</p>
            <div v-else-if="inviteeQuery.trim() && !isUuid(inviteeQuery.trim())" class="max-h-36 overflow-y-auto rounded-md border bg-background p-1">
              <div v-if="isSearchingUsers" class="flex items-center justify-center py-2 text-[11px] text-muted-foreground">
                <Loader2 class="mr-1.5 size-3 animate-spin" /> Searching…
              </div>
              <p v-else-if="inviteCandidates.length === 0" class="p-2 text-center text-[11px] text-muted-foreground">No matching users found.</p>
              <ul v-else class="space-y-0.5">
                <li v-for="u in inviteCandidates" :key="u.id">
                  <button type="button" class="flex w-full cursor-pointer items-center justify-between gap-2 rounded px-2 py-1 text-left text-xs hover:bg-accent" @click="inviteUserById(u.id, publicUserDisplayName(u))">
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

          <h3 class="pt-1 text-xs font-semibold text-muted-foreground">Invites</h3>
          <div v-if="invitesQuery.isPending.value" class="space-y-1.5">
            <Skeleton v-for="n in 2" :key="n" class="h-8 w-full rounded-md" />
          </div>
          <p v-else-if="invites.length === 0" class="text-[11px] text-muted-foreground">No invites yet.</p>
          <ul v-else class="space-y-1">
            <li v-for="invite in invites" :key="invite.id" class="flex items-center gap-2 rounded-md border bg-background px-2 py-1.5">
              <div class="min-w-0 flex-1">
                <p class="truncate text-xs">{{ userLabel(invite.invitee_id, currentUser, usersById) }}</p>
                <p class="text-[10px] text-muted-foreground">{{ formatDate(invite.created_at) }}</p>
              </div>
              <Badge :variant="statusVariant[invite.status]" class="text-[10px] capitalize">{{ invite.status }}</Badge>
              <Button v-if="invite.status === 'pending'" variant="ghost" size="sm" class="h-6 px-1.5 text-[11px] text-destructive" @click="revoke(invite)">
                Revoke
              </Button>
            </li>
            <li v-if="hasMoreInvites">
              <Button variant="ghost" size="sm" class="h-7 w-full text-xs" :disabled="isFetchingMoreInvites" @click="fetchMoreInvites()">
                <Loader2 v-if="isFetchingMoreInvites" class="size-3 animate-spin" /> Load more invites
              </Button>
            </li>
          </ul>
        </section>
      </div>
    </ScrollArea>

    <div v-if="room" class="border-t p-3">
      <Button v-if="!isOwner" variant="outline" size="sm" class="w-full text-destructive" :disabled="leaveMutation.isPending.value" @click="leave">
        <Loader2 v-if="leaveMutation.isPending.value" class="size-3.5 animate-spin" />
        <LogOut v-else class="size-3.5" />
        Leave room
      </Button>
      <p v-else class="text-center text-[11px] text-muted-foreground">Transfer ownership to another member before leaving.</p>
    </div>
  </aside>
</template>
