<script setup lang="ts">
import type { PublicUserDTO, RoomDTO, UserDTO } from '@/types/chat'
import { Copy, Hash, Loader2, LogOut, MessageCircle, Pencil, Plus, RefreshCw, User, Users } from 'lucide-vue-next'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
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
  'invite-accepted': [roomId: string]
  'refresh': []
  'load-more': []
  'edit-profile': []
  'logout': []
}>()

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
      <div class="flex items-center gap-1">
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Refresh rooms"
          @click="emit('refresh')"
        >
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
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>

    <PendingInvites @joined="(roomId) => emit('invite-accepted', roomId)" />

    <!-- Room List -->
    <ScrollArea class="min-h-0 flex-1">
      <div v-if="isLoading" class="space-y-2 p-3">
        <Skeleton v-for="n in 5" :key="n" class="h-10 w-full rounded-lg" />
      </div>

      <div
        v-else-if="rooms.length === 0"
        class="p-4 text-center text-xs text-muted-foreground"
      >
        No rooms yet. Click <strong>+</strong> above to start a group or a direct message.
      </div>

      <nav v-else class="space-y-0.5 p-2" aria-label="Rooms">
        <button
          v-for="room in rooms"
          :key="room.id"
          type="button"
          :class="
            cn(
              'flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm transition-colors cursor-pointer',
              room.id === props.selectedRoomId
                ? 'bg-primary text-primary-foreground font-medium'
                : 'text-foreground hover:bg-accent',
            )
          "
          @click="emit('select', room.id)"
        >
          <Users v-if="room.type === 'group'" class="size-4 shrink-0 opacity-75" />
          <User v-else-if="room.type === 'direct'" class="size-4 shrink-0 opacity-75" />
          <Hash v-else class="size-4 shrink-0 opacity-75" />
          <span class="truncate">{{ roomLabel(room, user.id, usersById) }}</span>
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
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Edit profile"
          title="Edit profile"
          @click="emit('edit-profile')"
        >
          <Pencil class="size-3.5" />
        </Button>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Copy my user ID"
          title="Copy my user ID"
          @click="copyMyId"
        >
          <Copy class="size-3.5" />
        </Button>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Sign out"
          @click="emit('logout')"
        >
          <LogOut class="size-3.5" />
        </Button>
      </div>
    </div>
  </aside>
</template>
