<script setup lang="ts">
import { Globe, Loader2, Search, Users } from 'lucide-vue-next'
import { ref, watch } from 'vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { useDiscoverRooms } from '@/composables/useRooms'

const props = defineProps<{
  joinedRoomIds: Set<string>
  isJoining: boolean
}>()

const emit = defineEmits<{
  join: [roomId: string]
  openRoom: [roomId: string]
}>()

const open = defineModel<boolean>('open', { default: false })
const searchQuery = ref('')

const {
  rooms,
  isPending,
  hasNextPage,
  isFetchingNextPage,
  fetchNextPage,
} = useDiscoverRooms(searchQuery, open)

watch(open, (isOpen) => {
  if (isOpen) {
    searchQuery.value = ''
  }
})
</script>

<template>
  <Dialog
    v-model:open="open"
    title="Discover public rooms"
    description="Browse and join public group conversations."
  >
    <div class="space-y-3">
      <div class="relative">
        <Search class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
        <Input
          v-model="searchQuery"
          class="pl-8 text-xs"
          placeholder="Search public rooms…"
        />
      </div>

      <ScrollArea class="h-64 rounded-md border">
        <div v-if="isPending" class="flex items-center justify-center py-8 text-xs text-muted-foreground">
          <Loader2 class="mr-2 size-4 animate-spin" /> Loading rooms…
        </div>
        <div v-else-if="rooms.length === 0" class="p-6 text-center text-xs text-muted-foreground">
          No public rooms found yet.
        </div>
        <ul v-else class="divide-y p-1">
          <li
            v-for="room in rooms"
            :key="room.id"
            class="flex items-center justify-between gap-2 rounded-md px-2.5 py-2 hover:bg-accent/50"
          >
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-1.5">
                <Globe class="size-3.5 shrink-0 text-muted-foreground" />
                <p class="truncate text-sm font-medium">{{ room.name }}</p>
                <Badge v-if="room.status === 'frozen'" variant="outline" class="text-[10px]">Frozen</Badge>
              </div>
              <p v-if="room.description" class="truncate text-[11px] text-muted-foreground">{{ room.description }}</p>
              <p class="flex items-center gap-1 text-[10px] text-muted-foreground">
                <Users class="size-2.5" /> {{ room.member_count ?? 0 }} member{{ room.member_count === 1 ? '' : 's' }}
              </p>
            </div>
            <Button
              v-if="props.joinedRoomIds.has(room.id)"
              variant="outline"
              size="sm"
              class="h-7 text-xs"
              @click="emit('openRoom', room.id); open = false"
            >
              Open
            </Button>
            <Button
              v-else
              size="sm"
              class="h-7 text-xs"
              :disabled="props.isJoining"
              @click="emit('join', room.id)"
            >
              Join
            </Button>
          </li>
          <li v-if="hasNextPage" class="pt-1">
            <Button
              variant="ghost"
              size="sm"
              class="h-7 w-full text-xs"
              :disabled="isFetchingNextPage"
              @click="fetchNextPage()"
            >
              <Loader2 v-if="isFetchingNextPage" class="size-3 animate-spin" />
              Load more
            </Button>
          </li>
        </ul>
      </ScrollArea>
    </div>
  </Dialog>
</template>
