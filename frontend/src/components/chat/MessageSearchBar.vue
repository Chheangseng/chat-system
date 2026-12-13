<script setup lang="ts">
import type { PublicUserDTO, UserDTO } from '@/types/chat'
import { Loader2, Search, X } from 'lucide-vue-next'
import { computed, onMounted, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { useMessageSearch } from '@/composables/useConversationMessages'
import { userLabel } from '@/lib/users'

const props = defineProps<{
  roomId: string
  currentUser: UserDTO
  usersById?: Record<string, PublicUserDTO>
}>()

const emit = defineEmits<{
  close: []
}>()

const searchQuery = ref('')
const inputWrapperRef = ref<HTMLElement | null>(null)

const {
  results,
  debouncedQuery,
  isPending,
  isError,
  error,
  hasNextPage,
  isFetchingNextPage,
  fetchNextPage,
} = useMessageSearch(() => props.roomId, searchQuery)

const hasActiveQuery = computed(() => Boolean(debouncedQuery.value))

watch(
  () => props.roomId,
  () => {
    searchQuery.value = ''
  },
)

onMounted(() => {
  const input = inputWrapperRef.value?.querySelector('input')
  input?.focus()
})

function formatTimestamp(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  return date.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function splitHighlight(text: string, query: string): { text: string, match: boolean }[] {
  if (!query) {
    return [{ text, match: false }]
  }
  const lowerText = text.toLowerCase()
  const lowerQuery = query.toLowerCase()
  const parts: { text: string, match: boolean }[] = []
  let start = 0
  let idx = lowerText.indexOf(lowerQuery, start)
  while (idx !== -1) {
    if (idx > start) {
      parts.push({ text: text.slice(start, idx), match: false })
    }
    parts.push({ text: text.slice(idx, idx + query.length), match: true })
    start = idx + query.length
    idx = lowerText.indexOf(lowerQuery, start)
  }
  if (start < text.length) {
    parts.push({ text: text.slice(start), match: false })
  }
  return parts.length > 0 ? parts : [{ text, match: false }]
}
</script>

<template>
  <section class="border-b bg-muted/30" aria-label="Search messages in room">
    <div ref="inputWrapperRef" class="flex items-center gap-2 px-4 py-2">
      <div class="relative flex-1">
        <Search class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
        <Input
          v-model="searchQuery"
          class="h-8 bg-background pr-7 pl-8 text-xs"
          placeholder="Search messages in this room…"
          aria-label="Search messages"
          @keydown.esc="emit('close')"
        />
        <button
          v-if="searchQuery"
          type="button"
          class="absolute top-1/2 right-2 -translate-y-1/2 cursor-pointer text-muted-foreground hover:text-foreground"
          aria-label="Clear message search"
          @click="searchQuery = ''"
        >
          <X class="size-3.5" />
        </button>
      </div>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label="Close message search"
        @click="emit('close')"
      >
        <X class="size-4" />
      </Button>
    </div>

    <div v-if="hasActiveQuery" class="border-t bg-background/80">
      <div v-if="isPending" class="flex items-center justify-center py-5 text-xs text-muted-foreground">
        <Loader2 class="mr-2 size-3.5 animate-spin" />
        Searching messages…
      </div>

      <div v-else-if="isError" class="px-4 py-3 text-xs text-destructive">
        {{ error?.message || 'Failed to search messages.' }}
      </div>

      <div v-else-if="results.length === 0" class="px-4 py-4 text-center text-xs text-muted-foreground">
        No messages match "{{ debouncedQuery }}".
      </div>

      <ScrollArea v-else class="max-h-64">
        <ul class="divide-y px-4 py-1">
          <li v-for="msg in results" :key="msg.id" class="py-2 text-xs">
            <div class="mb-0.5 flex items-baseline justify-between gap-2">
              <span class="font-medium text-foreground">
                {{ msg.sender_id === currentUser.id ? userLabel(msg.sender_id, currentUser, usersById) : (msg.sender_name || userLabel(msg.sender_id, currentUser, usersById)) }}
              </span>
              <span class="shrink-0 text-[10px] text-muted-foreground">
                {{ formatTimestamp(msg.created_at) }}
              </span>
            </div>
            <p class="whitespace-pre-wrap break-words text-muted-foreground">
              <template v-for="(part, i) in splitHighlight(msg.content, debouncedQuery)" :key="i">
                <mark v-if="part.match" class="rounded-xs bg-yellow-200/80 px-0.5 text-foreground dark:bg-yellow-500/30">{{ part.text }}</mark>
                <span v-else>{{ part.text }}</span>
              </template>
            </p>
          </li>
        </ul>

        <div v-if="hasNextPage" class="border-t px-4 py-1.5">
          <Button
            variant="ghost"
            size="sm"
            class="h-7 w-full text-xs"
            :disabled="isFetchingNextPage"
            @click="fetchNextPage()"
          >
            <Loader2 v-if="isFetchingNextPage" class="size-3 animate-spin" />
            Load more results
          </Button>
        </div>
      </ScrollArea>
    </div>
  </section>
</template>
