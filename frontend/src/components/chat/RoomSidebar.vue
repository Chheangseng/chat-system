<script setup lang="ts">
import type { PublicUserDTO, RoomDTO, RoomFilterType, UserDTO } from '@/types/chat'
import {
  Archive,
  Compass,
  Copy,
  Globe,
  Hash,
  Loader2,
  LogOut,
  MessageCircle,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Snowflake,
  User,
  Users,
  X,
} from 'lucide-vue-next'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Skeleton } from '@/components/ui/skeleton'
import { useToast } from '@/composables/useToast'
import { cn } from '@/lib/utils'
import { roomLabel } from '@/lib/users'
import PendingInvites from './PendingInvites.vue'

const props = defineProps<{
  user: UserDTO
  rooms: RoomDTO[]
  selectedRoomId: string
  isLoading: boolean
  hasMore: boolean
  isLoadingMore: boolean
  usersById?: Record<string, PublicUserDTO>
}>()

const emit = defineEmits<{
  'select': [roomId: string]
  'new-group': []
  'new-direct': []
  'discover': []
  'invite-accepted': [roomId: string]
  'refresh': []
  'load-more': []
  'edit-profile': []
  'logout': []
}>()

const searchQuery = defineModel<string>('searchQuery', { default: '' })
const roomType = defineModel<RoomFilterType>('roomType', { default: 'all' })

const roomTypeOptions: { value: RoomFilterType; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'direct', label: 'Direct' },
  { value: 'group', label: 'Group' },
]

const { toast } = useToast()

async function copyMyId(): Promise<void> {
  try {
    await navigator.clipboard.writeText(props.user.id)
    toast({ title: 'Your user ID was copied', description: 'Share it so others can invite or message you.' })
  }
  catch {
    toast({ title: 'Could not copy', description: props.user.id, variant: 'destructive' })
  }
}

function userInitials(user: UserDTO): string {
  const source = user.name?.trim() || user.username
  return source.slice(0, 2).toUpperCase()
}
</script>

<template>
  <aside class="flex h-full w-64 shrink-0 flex-col border-r bg-muted/20">
    <!-- Sidebar Header -->
    <div class="flex items-center justify-between border-b px-3 py-2.5">
      <span class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
        Conversations
      </span>
      <div class="flex items-center gap-0.5">
        <Button variant="ghost" size="icon-sm" aria-label="Discover public rooms" title="Discover public rooms" @click="emit('discover')">
          <Compass class="size-3.5" />
        </Button>
        <Button variant="ghost" size="icon-sm" aria-label="Refresh rooms" @click="emit('refresh')">
          <RefreshCw class="size-3.5" />
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button variant="ghost" size="icon-sm" aria-label="New conversation">
              <Plus class="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem @select="emit('new-group')">
              <Users /> New group
            </DropdownMenuItem>
            <DropdownMenuItem @select="emit('new-direct')">
              <MessageCircle /> New direct message
            </DropdownMenuItem>
            <DropdownMenuItem @select="emit('discover')">
              <Compass /> Discover public rooms
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>

    <PendingInvites @joined="(roomId) => emit('invite-accepted', roomId)" />

    <!-- Search & Filter Rooms -->
    <div class="space-y-2 border-b px-2.5 py-2">
      <div class="relative">
        <Search class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
        <Input v-model="searchQuery" class="h-8 pr-7 pl-8 text-xs" placeholder="Search rooms…" aria-label="Search rooms" />
        <button
          v-if="searchQuery"
          type="button"
          class="absolute top-1/2 right-2 -translate-y-1/2 cursor-pointer text-muted-foreground hover:text-foreground"
          aria-label="Clear room search"
          @click="searchQuery = ''"
        >
          <X class="size-3.5" />
        </button>
      </div>
      <div class="grid grid-cols-3 gap-1 rounded-md bg-muted p-0.5" role="group" aria-label="Filter rooms by type">
        <button
          v-for="option in roomTypeOptions"
          :key="option.value"
          type="button"
          :aria-pressed="roomType === option.value"
          :class="
            cn(
              'cursor-pointer rounded-sm px-2 py-1 text-[11px] font-medium transition-colors',
              roomType === option.value ? 'bg-background text-foreground shadow-xs' : 'text-muted-foreground hover:text-foreground',
            )
          "
          @click="roomType = option.value"
        >
          {{ option.label }}
        </button>
      </div>
    </div>

    <!-- Room List -->
    <ScrollArea class="min-h-0 flex-1">
      <div v-if="isLoading" class="space-y-2 p-3">
        <Skeleton v-for="n in 5" :key="n" class="h-10 w-full rounded-lg" />
      </div>

      <div v-else-if="rooms.length === 0" class="p-4 text-center text-xs text-muted-foreground">
        <template v-if="searchQuery.trim()">No rooms match "{{ searchQuery.trim() }}".</template>
        <template v-else-if="roomType === 'direct'">No direct messages yet.</template>
        <template v-else-if="roomType === 'group'">No group rooms yet.</template>
        <template v-else>No rooms yet. Click <strong>+</strong> to create one or browse public rooms.</template>
      </div>

      <nav v-else class="space-y-0.5 p-2" aria-label="Rooms">
        <button
          v-for="room in rooms"
          :key="room.id"
          type="button"
          :class="
            cn(
              'flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-sm transition-colors cursor-pointer',
              room.id === props.selectedRoomId
                ? 'bg-primary text-primary-foreground font-medium'
                : 'text-foreground hover:bg-accent',
            )
          "
          @click="emit('select', room.id)"
        >
          <Globe v-if="room.type === 'group' && room.visibility === 'public'" class="size-4 shrink-0 opacity-75" />
          <Users v-else-if="room.type === 'group'" class="size-4 shrink-0 opacity-75" />
          <User v-else-if="room.type === 'direct'" class="size-4 shrink-0 opacity-75" />
          <Hash v-else class="size-4 shrink-0 opacity-75" />

          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-1.5">
              <span class="min-w-0 flex-1 truncate">{{ roomLabel(room, user.id, usersById) }}</span>
              <Snowflake v-if="room.status === 'frozen'" class="size-3 shrink-0 opacity-75" aria-label="Frozen" />
              <Archive v-else-if="room.status === 'archived'" class="size-3 shrink-0 opacity-75" aria-label="Archived" />
              <Badge
                v-if="room.unread_count && room.unread_count > 0 && room.id !== props.selectedRoomId"
                variant="default"
                class="h-4 min-w-4 shrink-0 rounded-full px-1 text-[10px] tabular-nums"
              >
                {{ room.unread_count > 99 ? '99+' : room.unread_count }}
              </Badge>
            </div>
            <p
              v-if="room.last_message?.content"
              :class="
                cn(
                  'truncate text-xs font-normal',
                  room.id === props.selectedRoomId ? 'text-primary-foreground/80' : 'text-muted-foreground',
                )
              "
            >
              {{ room.last_message.content }}
            </p>
          </div>
        </button>

        <Button
          v-if="hasMore"
          variant="ghost"
          size="sm"
          class="mt-1 h-7 w-full text-xs"
          :disabled="isLoadingMore"
          @click="emit('load-more')"
        >
          <Loader2 v-if="isLoadingMore" class="size-3 animate-spin" />
          Load more rooms
        </Button>
      </nav>
    </ScrollArea>

    <!-- Current User Footer -->
    <div class="flex items-center justify-between gap-2 border-t bg-background px-3 py-2.5">
      <div class="flex min-w-0 items-center gap-2">
        <Avatar class="size-7 border">
          <AvatarFallback>{{ userInitials(user) }}</AvatarFallback>
        </Avatar>
        <div class="min-w-0">
          <p class="truncate text-xs font-medium">{{ user.name?.trim() || user.username }}</p>
          <p class="truncate text-[10px] text-muted-foreground">{{ user.email }}</p>
        </div>
      </div>
      <div class="flex items-center">
        <Button variant="ghost" size="icon-sm" aria-label="Edit profile" title="Edit profile" @click="emit('edit-profile')">
          <Pencil class="size-3.5" />
        </Button>
        <Button variant="ghost" size="icon-sm" aria-label="Copy my user ID" title="Copy my user ID" @click="copyMyId">
          <Copy class="size-3.5" />
        </Button>
        <Button variant="ghost" size="icon-sm" aria-label="Sign out" @click="emit('logout')">
          <LogOut class="size-3.5" />
        </Button>
      </div>
    </div>
  </aside>
</template>
