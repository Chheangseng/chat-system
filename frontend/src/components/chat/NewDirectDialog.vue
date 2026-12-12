<script setup lang="ts">
import type { PublicUserDTO } from '@/types/chat'
import { Check, Loader2, Search } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { useUserSearch } from '@/composables/useUsers'
import { isUuid, publicUserDisplayName } from '@/lib/users'

const props = defineProps<{
  isPending: boolean
  currentUserId: string
}>()

const emit = defineEmits<{
  submit: [payload: { targetUserId: string }]
}>()

const open = defineModel<boolean>('open', { default: false })

const searchQuery = ref('')
const selectedUserId = ref('')

const {
  users,
  isPending: isSearching,
  hasNextPage,
  isFetchingNextPage,
  fetchNextPage,
} = useUserSearch(searchQuery, open)

const candidates = computed<PublicUserDTO[]>(() =>
  users.value.filter(u => u.id.toLowerCase() !== props.currentUserId.toLowerCase()),
)

watch(open, (isOpen) => {
  if (isOpen) {
    searchQuery.value = ''
    selectedUserId.value = ''
  }
})

const effectiveTargetId = computed(() => {
  if (selectedUserId.value) {
    return selectedUserId.value
  }
  const trimmed = searchQuery.value.trim()
  return isUuid(trimmed) ? trimmed : ''
})

const validationError = computed(() => {
  const value = effectiveTargetId.value
  if (!value) {
    return null
  }
  if (value.toLowerCase() === props.currentUserId.toLowerCase()) {
    return 'You can\'t start a direct message with yourself.'
  }
  return null
})

const canSubmit = computed(() => Boolean(effectiveTargetId.value) && !validationError.value && !props.isPending)

function selectUser(user: PublicUserDTO): void {
  selectedUserId.value = selectedUserId.value === user.id ? '' : user.id
}

function handleSubmit(): void {
  if (canSubmit.value) {
    emit('submit', { targetUserId: effectiveTargetId.value })
  }
}
</script>

<template>
  <Dialog
    v-model:open="open"
    title="New direct message"
    description="Search for a user by name or email, or paste their user ID."
  >
    <form class="space-y-3" @submit.prevent="handleSubmit">
      <div class="relative">
        <Search class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
        <Input
          v-model="searchQuery"
          class="pl-8 text-xs"
          placeholder="Search name, email, or paste user ID…"
          @input="selectedUserId = ''"
        />
      </div>

      <ScrollArea class="h-48 rounded-md border">
        <div v-if="isSearching" class="flex items-center justify-center py-8 text-xs text-muted-foreground">
          <Loader2 class="mr-2 size-3.5 animate-spin" />
          Loading users…
        </div>
        <div v-else-if="candidates.length === 0" class="p-4 text-center text-xs text-muted-foreground">
          {{ isUuid(searchQuery.trim()) ? 'Press Start chat to message this user ID.' : 'No matching users found.' }}
        </div>
        <ul v-else class="divide-y p-1">
          <li v-for="u in candidates" :key="u.id">
            <button
              type="button"
              class="flex w-full cursor-pointer items-center gap-2.5 rounded-md px-2 py-1.5 text-left text-xs transition-colors hover:bg-accent"
              :class="selectedUserId === u.id ? 'bg-accent' : ''"
              @click="selectUser(u)"
            >
              <Avatar class="size-6 border">
                <AvatarFallback class="text-[10px]">
                  {{ publicUserDisplayName(u).slice(0, 2).toUpperCase() }}
                </AvatarFallback>
              </Avatar>
              <div class="min-w-0 flex-1">
                <p class="truncate font-medium">{{ publicUserDisplayName(u) }}</p>
                <p class="truncate text-[11px] text-muted-foreground">{{ u.email }}</p>
              </div>
              <Check v-if="selectedUserId === u.id" class="size-3.5 shrink-0 text-primary" />
            </button>
          </li>
          <li v-if="hasNextPage" class="pt-1">
            <Button
              type="button"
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

      <p v-if="validationError" class="text-xs text-destructive">
        {{ validationError }}
      </p>

      <div class="flex justify-end gap-2">
        <Button type="button" variant="outline" size="sm" @click="open = false">
          Cancel
        </Button>
        <Button type="submit" size="sm" :disabled="!canSubmit">
          <Loader2 v-if="isPending" class="size-3.5 animate-spin" />
          Start chat
        </Button>
      </div>
    </form>
  </Dialog>
</template>
