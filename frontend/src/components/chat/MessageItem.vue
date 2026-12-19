<script setup lang="ts">
import type { ChatMessage, SenderProfile } from '@/types/chat'
import {
  AlertCircle,
  Check,
  CheckCheck,
  Download,
  Loader2,
  Paperclip,
  Pencil,
  Reply,
  RotateCcw,
  SmilePlus,
  Trash2,
  X,
} from 'lucide-vue-next'
import { computed, nextTick, ref } from 'vue'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

const QUICK_EMOJIS = ['👍', '❤️', '😂', '🎉', '🔥', '👀']

const props = defineProps<{
  message: ChatMessage
  isOwn: boolean
  currentUserId: string
  sender?: SenderProfile
  showAvatar?: boolean
  showSenderName?: boolean
  canEdit?: boolean
  canDelete?: boolean
  replySnippet?: string
  isDelivered?: boolean
  isRead?: boolean
}>()

const emit = defineEmits<{
  retry: [message: ChatMessage]
  edit: [payload: { messageId: string; content: string }]
  delete: [messageId: string]
  reply: [message: ChatMessage]
  react: [payload: { messageId: string; emoji: string; hasReacted: boolean }]
}>()

const displayName = computed(() => {
  if (props.isOwn) {
    return 'You'
  }
  return props.sender?.name ?? props.message.sender_name ?? props.message.senderName ?? `User ${props.message.sender_id.slice(0, 6)}`
})

const avatarUrl = computed(() => props.sender?.avatarUrl ?? props.message.senderAvatarUrl)

const initials = computed(() => {
  const parts = displayName.value.trim().split(/\s+/)
  const first = parts[0]?.[0] ?? 'U'
  const second = parts[1]?.[0] ?? ''
  return (first + second).toUpperCase()
})

const shortTime = computed(() => {
  const date = new Date(props.message.created_at)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  return new Intl.DateTimeFormat(undefined, {
    hour: '2-digit',
    minute: '2-digit',
  }).format(date)
})

const fullTimestamp = computed(() => {
  const date = new Date(props.message.created_at)
  if (Number.isNaN(date.getTime())) {
    return props.message.created_at
  }
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'medium',
  }).format(date)
})

const isPending = computed(() => props.message.status === 'sending')
const isFailed = computed(() => props.message.status === 'failed')

const isEdited = computed(() => {
  if (props.message.edited_at) {
    return true
  }
  if (!props.message.updated_at || !props.message.created_at) {
    return false
  }
  const createdMs = new Date(props.message.created_at).getTime()
  const updatedMs = new Date(props.message.updated_at).getTime()
  return !Number.isNaN(createdMs) && !Number.isNaN(updatedMs) && updatedMs - createdMs > 1000
})

const isEditing = ref(false)
const showReactionPicker = ref(false)
const editDraft = ref('')
const editInputRef = ref<HTMLTextAreaElement | null>(null)

async function startEditing(): Promise<void> {
  editDraft.value = props.message.content
  isEditing.value = true
  await nextTick()
  editInputRef.value?.focus()
  editInputRef.value?.setSelectionRange(editDraft.value.length, editDraft.value.length)
}

function cancelEditing(): void {
  isEditing.value = false
  editDraft.value = ''
}

function submitEdit(): void {
  const trimmed = editDraft.value.trim()
  if (!trimmed) {
    return
  }
  if (trimmed === props.message.content) {
    cancelEditing()
    return
  }
  emit('edit', { messageId: props.message.id, content: trimmed })
  cancelEditing()
}

function handleEditKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    event.preventDefault()
    cancelEditing()
  }
  else if (event.key === 'Enter' && !event.shiftKey) {
    event.preventDefault()
    submitEdit()
  }
}

function toggleEmoji(emoji: string): void {
  const existing = props.message.reactions?.find(r => r.emoji === emoji)
  const hasReacted = Boolean(existing?.user_ids?.includes(props.currentUserId))
  showReactionPicker.value = false
  emit('react', { messageId: props.message.id, emoji, hasReacted })
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}
</script>

<template>
  <div
    :class="
      cn(
        'group flex w-full items-end gap-2.5 px-4 py-1',
        isOwn ? 'justify-end' : 'justify-start',
      )
    "
  >
    <!-- Incoming avatar column -->
    <div v-if="!isOwn" class="w-8 shrink-0">
      <Avatar v-if="showAvatar" class="size-8 border">
        <AvatarImage v-if="avatarUrl" :src="avatarUrl" :alt="displayName" />
        <AvatarFallback>{{ initials }}</AvatarFallback>
      </Avatar>
    </div>

    <!-- Message column -->
    <div
      :class="
        cn(
          'flex max-w-[75%] flex-col gap-1 sm:max-w-[68%]',
          isOwn ? 'items-end' : 'items-start',
        )
      "
    >
      <span
        v-if="!isOwn && showSenderName"
        class="px-1 text-xs font-medium text-muted-foreground"
      >
        {{ displayName }}
      </span>

      <div :class="cn('flex items-center gap-1.5', !isOwn && 'flex-row-reverse')">
        <!-- Hover action bar -->
        <div
          v-if="!isPending && !isFailed && !isEditing"
          class="relative flex items-center gap-0.5 opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100"
        >
          <Button
            variant="ghost"
            size="icon-sm"
            class="size-6 text-muted-foreground hover:text-foreground"
            aria-label="React"
            @click="showReactionPicker = !showReactionPicker"
          >
            <SmilePlus class="size-3.5" />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            class="size-6 text-muted-foreground hover:text-foreground"
            aria-label="Reply"
            @click="emit('reply', message)"
          >
            <Reply class="size-3.5" />
          </Button>
          <Button
            v-if="isOwn && canEdit"
            variant="ghost"
            size="icon-sm"
            class="size-6 text-muted-foreground hover:text-foreground"
            aria-label="Edit message"
            @click="startEditing"
          >
            <Pencil class="size-3.5" />
          </Button>
          <Button
            v-if="canDelete"
            variant="ghost"
            size="icon-sm"
            class="size-6 text-muted-foreground hover:text-destructive"
            aria-label="Delete message"
            @click="emit('delete', message.id)"
          >
            <Trash2 class="size-3.5" />
          </Button>

          <!-- Quick emoji popover -->
          <div
            v-if="showReactionPicker"
            class="absolute -top-9 z-20 flex items-center gap-0.5 rounded-full border bg-background px-1.5 py-0.5 shadow-md"
            :class="isOwn ? 'right-0' : 'left-0'"
          >
            <button
              v-for="emoji in QUICK_EMOJIS"
              :key="emoji"
              type="button"
              class="cursor-pointer rounded-full px-1 py-0.5 text-sm hover:bg-accent"
              @click="toggleEmoji(emoji)"
            >
              {{ emoji }}
            </button>
          </div>
        </div>

        <!-- Inline Edit Form -->
        <div
          v-if="isEditing"
          class="flex w-full min-w-56 flex-col gap-2 rounded-2xl border bg-background p-2.5 shadow-xs"
        >
          <textarea
            ref="editInputRef"
            v-model="editDraft"
            rows="2"
            maxlength="4000"
            class="w-full resize-none rounded-md border bg-muted/40 px-2.5 py-1.5 text-sm leading-relaxed text-foreground outline-none focus:border-ring"
            aria-label="Edit message content"
            @keydown="handleEditKeydown"
          />
          <div class="flex items-center justify-end gap-1.5">
            <Button variant="ghost" size="sm" class="h-7 px-2 text-xs" @click="cancelEditing">
              <X class="size-3.5" /> Cancel
            </Button>
            <Button size="sm" class="h-7 px-2.5 text-xs" :disabled="!editDraft.trim()" @click="submitEdit">
              <Check class="size-3.5" /> Save
            </Button>
          </div>
        </div>

        <!-- Message bubble -->
        <div
          v-else
          :class="
            cn(
              'rounded-2xl px-3.5 py-2 text-sm leading-relaxed break-words whitespace-pre-wrap shadow-xs transition-opacity',
              isOwn
                ? 'rounded-br-sm bg-primary text-primary-foreground'
                : 'rounded-bl-sm bg-muted text-foreground',
              isPending && 'opacity-70',
              isFailed && 'border border-destructive/50 bg-destructive/10 text-destructive',
            )
          "
        >
          <!-- Reply preview -->
          <div
            v-if="message.reply_to_id"
            class="mb-1.5 truncate rounded border-l-2 px-2 py-0.5 text-[11px] opacity-80"
            :class="isOwn ? 'border-primary-foreground/60 bg-primary-foreground/10' : 'border-primary/60 bg-background/60'"
          >
            {{ replySnippet || 'Replied to a message' }}
          </div>

          <div v-if="message.content">{{ message.content }}</div>

          <!-- Attachments -->
          <div v-if="message.attachments?.length" class="mt-2 space-y-1.5">
            <template v-for="att in message.attachments" :key="att.id">
              <a
                v-if="att.content_type.startsWith('image/') && att.download_url"
                :href="att.download_url"
                target="_blank"
                rel="noopener noreferrer"
                class="block overflow-hidden rounded-lg border"
              >
                <img :src="att.download_url" :alt="att.filename" class="max-h-56 w-auto object-cover" />
              </a>
              <a
                v-else
                :href="att.download_url"
                target="_blank"
                rel="noopener noreferrer"
                class="flex items-center gap-2 rounded-lg border px-2.5 py-1.5 text-xs hover:opacity-90"
                :class="isOwn ? 'border-primary-foreground/20 bg-primary-foreground/10' : 'bg-background/70'"
              >
                <Paperclip class="size-3.5 shrink-0" />
                <span class="truncate">{{ att.filename }}</span>
                <span class="shrink-0 opacity-70">{{ formatBytes(att.size_bytes) }}</span>
                <Download class="ml-auto size-3.5 shrink-0" />
              </a>
            </template>
          </div>
        </div>
      </div>

      <!-- Reactions bar -->
      <div v-if="message.reactions?.length" class="flex flex-wrap gap-1 px-1">
        <button
          v-for="r in message.reactions"
          :key="r.emoji"
          type="button"
          class="inline-flex cursor-pointer items-center gap-1 rounded-full border px-1.5 py-0.5 text-[11px] transition-colors"
          :class="r.user_ids.includes(currentUserId) ? 'border-primary bg-primary/10 text-primary' : 'bg-background hover:bg-accent'"
          @click="toggleEmoji(r.emoji)"
        >
          <span>{{ r.emoji }}</span>
          <span class="tabular-nums">{{ r.count }}</span>
        </button>
      </div>

      <!-- Footer metadata row -->
      <div class="flex items-center gap-1.5 px-1 text-[11px] text-muted-foreground">
        <Tooltip>
          <TooltipTrigger as-child>
            <time :datetime="message.created_at" class="cursor-default tabular-nums">
              {{ shortTime }}
            </time>
          </TooltipTrigger>
          <TooltipContent>{{ fullTimestamp }}</TooltipContent>
        </Tooltip>

        <span v-if="isEdited" class="italic text-muted-foreground/80">
          (edited)
        </span>

        <template v-if="isOwn">
          <span v-if="isPending" class="inline-flex items-center gap-1 text-muted-foreground">
            <Loader2 class="size-3 animate-spin" />
            <span>Sending</span>
          </span>

          <template v-else-if="isFailed">
            <Badge variant="destructive" class="h-4 px-1.5 text-[10px]">
              <AlertCircle class="size-2.5" />
              Failed
            </Badge>
            <Button
              variant="link"
              size="sm"
              class="h-auto p-0 text-[11px] text-destructive"
              @click="emit('retry', message)"
            >
              <RotateCcw class="size-3" />
              Retry
            </Button>
          </template>

          <Tooltip v-else>
            <TooltipTrigger as-child>
              <span class="inline-flex items-center" :class="isRead ? 'text-primary' : 'text-muted-foreground'">
                <CheckCheck v-if="isRead || isDelivered" class="size-3" />
                <Check v-else class="size-3" />
              </span>
            </TooltipTrigger>
            <TooltipContent>{{ isRead ? 'Read' : isDelivered ? 'Delivered' : 'Sent' }}</TooltipContent>
          </Tooltip>
        </template>
      </div>
    </div>
  </div>
</template>
