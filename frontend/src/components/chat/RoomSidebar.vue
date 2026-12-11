<script setup lang="ts">
import type { RoomDTO, UserDTO } from '@/types/chat'
import { Hash, Loader2, LogOut, Plus, RefreshCw, User, Users } from 'lucide-vue-next'
import { ref } from 'vue'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

const props = defineProps<{
  user: UserDTO
  rooms: RoomDTO[]
  selectedRoomId: string
  isLoading: boolean
  isCreatingGroup: boolean
}>()

const emit = defineEmits<{
  select: [roomId: string]
  'create-group': [name: string]
  refresh: []
  logout: []
}>()

const showCreateForm = ref(false)
const newGroupName = ref('')

function handleCreateGroup(): void {
  const name = newGroupName.value.trim()
  if (!name) {
    return
  }
  emit('create-group', name)
  newGroupName.value = ''
  showCreateForm.value = false
}

function roomLabel(room: RoomDTO): string {
  if (room.name) {
    return room.name
  }
  return room.type === 'direct' ? `Direct (${room.id.slice(0, 6)})` : `Room ${room.id.slice(0, 6)}`
}

function userInitials(username: string): string {
  return username.slice(0, 2).toUpperCase()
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
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="New group room"
          @click="showCreateForm = !showCreateForm"
        >
          <Plus class="size-4" />
        </Button>
      </div>
    </div>

    <!-- Inline New Group Form -->
    <form
      v-if="showCreateForm"
      class="flex items-center gap-1.5 border-b bg-background p-2"
      @submit.prevent="handleCreateGroup"
    >
      <Input
        v-model="newGroupName"
        placeholder="Group name…"
        class="h-8 text-xs"
        maxlength="100"
        required
      />
      <Button type="submit" size="sm" :disabled="isCreatingGroup">
        <Loader2 v-if="isCreatingGroup" class="size-3.5 animate-spin" />
        <span v-else>Add</span>
      </Button>
    </form>

    <!-- Room List -->
    <ScrollArea class="min-h-0 flex-1">
      <div v-if="isLoading" class="space-y-2 p-3">
        <Skeleton v-for="n in 5" :key="n" class="h-10 w-full rounded-lg" />
      </div>

      <div
        v-else-if="rooms.length === 0"
        class="p-4 text-center text-xs text-muted-foreground"
      >
        No rooms yet. Click <strong>+</strong> above to create a group room.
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
          <span class="truncate">{{ roomLabel(room) }}</span>
        </button>
      </nav>
    </ScrollArea>

    <!-- Current User Footer -->
    <div class="flex items-center justify-between gap-2 border-t bg-background px-3 py-2.5">
      <div class="flex min-w-0 items-center gap-2">
        <Avatar class="size-7 border">
          <AvatarFallback>{{ userInitials(user.username) }}</AvatarFallback>
        </Avatar>
        <div class="min-w-0">
          <p class="truncate text-xs font-medium">{{ user.username }}</p>
          <p class="truncate text-[10px] text-muted-foreground">{{ user.email }}</p>
        </div>
      </div>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label="Sign out"
        @click="emit('logout')"
      >
        <LogOut class="size-3.5" />
      </Button>
    </div>
  </aside>
</template>
