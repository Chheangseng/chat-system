<script setup lang="ts">
import type { PublicUserDTO } from '@/types/chat'
import { Check, Loader2, Search, X } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { useUserSearch } from '@/composables/useUsers'
import { publicUserDisplayName } from '@/lib/users'

const MAX_INVITEES = 50

const props = defineProps<{
  isPending: boolean
  currentUserId: string
}>()

const emit = defineEmits<{
  submit: [payload: { name: string, inviteeIds: string[] }]
}>()

const open = defineModel<boolean>('open', { default: false })

const name = ref('')
const searchQuery = ref('')
const selectedUsers = ref<PublicUserDTO[]>([])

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

const selectedIds = computed(() => new Set(selectedUsers.value.map(u => u.id)))

watch(open, (isOpen) => {
  if (isOpen) {
    name.value = ''
    searchQuery.value = ''
    selectedUsers.value = []
  }
})

const validationError = computed(() => {
  if (selectedUsers.value.length > MAX_INVITEES) {
    return `You can invite at most ${MAX_INVITEES} users at once.`
  }
  return null
})

const canSubmit = computed(
  () => name.value.trim().length > 0 && !validationError.value && !props.isPending,
)

function toggleUser(user: PublicUserDTO): void {
  if (selectedIds.value.has(user.id)) {
    selectedUsers.value = selectedUsers.value.filter(u => u.id !== user.id)
  }
  else if (selectedUsers.value.length < MAX_INVITEES) {
    selectedUsers.value = [...selectedUsers.value, user]
  }
}

function removeSelected(userId: string): void {
  selectedUsers.value = selectedUsers.value.filter(u => u.id !== userId)
}

function handleSubmit(): void {
  if (!canSubmit.value) {
    return
  }
  emit('submit', {
    name: name.value.trim(),
    inviteeIds: selectedUsers.value.map(u => u.id),
  })
}
</script>

<template>
  <Dialog
    v-model:open="open"
    title="New group"
    description="Create a group room and optionally invite users."
  >
    <form class="space-y-3" @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label for="group-name" class="text-xs font-medium">Group name</label>
        <Input id="group-name" v-model="name" maxlength="100" placeholder="e.g. Weekend plans" required />
      </div>

      <div class="space-y-1.5">
        <label class="text-xs font-medium">
          Invite users <span class="font-normal text-muted-foreground">(optional)</span>
        </label>

        <div v-if="selectedUsers.length > 0" class="flex flex-wrap gap-1">
          <Badge
            v-for="u in selectedUsers"
            :key="u.id"
            variant="secondary"
            class="gap-1 pr-1 text-[11px]"
          >
            {{ publicUserDisplayName(u) }}
            <button
              type="button"
              class="cursor-pointer rounded-full p-0.5 hover:bg-muted"
              :aria-label="`Remove ${publicUserDisplayName(u)}`"
              @click="removeSelected(u.id)"
            >
              <X class="size-2.5" />
            </button>
          </Badge>
        </div>

        <div class="relative">
          <Search class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            v-model="searchQuery"
            class="pl-8 text-xs"
            placeholder="Search users by name or email…"
          />
        </div>

        <ScrollArea class="h-40 rounded-md border">
          <div v-if="isSearching" class="flex items-center justify-center py-6 text-xs text-muted-foreground">
            <Loader2 class="mr-2 size-3.5 animate-spin" />
            Loading users…
          </div>
          <div v-else-if="candidates.length === 0" class="p-4 text-center text-xs text-muted-foreground">
            No matching users found.
          </div>
          <ul v-else class="divide-y p-1">
            <li v-for="u in candidates" :key="u.id">
              <button
                type="button"
                class="flex w-full cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors hover:bg-accent"
                :class="selectedIds.has(u.id) ? 'bg-accent/70' : ''"
                @click="toggleUser(u)"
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
                <Check v-if="selectedIds.has(u.id)" class="size-3.5 shrink-0 text-primary" />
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
        <p v-else-if="selectedUsers.length" class="text-xs text-muted-foreground">
          {{ selectedUsers.length }} user{{ selectedUsers.length === 1 ? '' : 's' }} will be invited.
        </p>
      </div>

      <div class="flex justify-end gap-2">
        <Button type="button" variant="outline" size="sm" @click="open = false">
          Cancel
        </Button>
        <Button type="submit" size="sm" :disabled="!canSubmit">
          <Loader2 v-if="isPending" class="size-3.5 animate-spin" />
          Create group
        </Button>
      </div>
    </form>
  </Dialog>
</template>
