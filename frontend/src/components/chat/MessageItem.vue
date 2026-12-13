<script setup lang="ts">
import type { ChatMessage, SenderProfile } from '@/types/chat'
import { AlertCircle, Check, Loader2, Pencil, RotateCcw, Trash2, X } from 'lucide-vue-next'
import { computed, nextTick, ref } from 'vue'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

const props = defineProps<{
  message: ChatMessage
  isOwn: boolean
  sender?: SenderProfile
  showAvatar?: boolean
  showSenderName?: boolean
  canEdit?: boolean
  canDelete?: boolean
}>()

const emit = defineEmits<{
  retry: [message: ChatMessage]
  edit: [payload: { messageId: string; content: string }]
  delete: [messageId: string]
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
  if (!props.message.updated_at || !props.message.created_at) {
    return false
  }
  const createdMs = new Date(props.message.created_at).getTime()
  const updatedMs = new Date(props.message.updated_at).getTime()
  if (Number.isNaN(createdMs) || Number.isNaN(updatedMs)) {
    return false
  }
  return updatedMs - createdMs > 1000
})

const isEditing = ref(false)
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

      <div class="flex items-center gap-1.5">
        <!-- Edit & Delete actions for own sent messages -->
        <div
          v-if="isOwn && !isPending && !isFailed && !isEditing"
          class="flex items-center gap-0.5"
        >
          <Tooltip v-if="canEdit">
            <TooltipTrigger as-child>
              <Button
                variant="ghost"
                size="icon-sm"
                class="text-muted-foreground opacity-0 transition-opacity hover:text-foreground group-hover:opacity-100 focus-visible:opacity-100"
                aria-label="Edit message"
                @click="startEditing"
              >
                <Pencil class="size-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Edit message</TooltipContent>
          </Tooltip>

          <Tooltip v-if="canDelete">
            <TooltipTrigger as-child>
              <Button
                variant="ghost"
                size="icon-sm"
                class="text-muted-foreground opacity-0 transition-opacity hover:text-destructive group-hover:opacity-100 focus-visible:opacity-100"
                aria-label="Delete message"
                @click="emit('delete', message.id)"
              >
                <Trash2 class="size-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Delete message</TooltipContent>
          </Tooltip>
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
            <Button
              variant="ghost"
              size="sm"
              class="h-7 px-2 text-xs"
              @click="cancelEditing"
            >
              <X class="size-3.5" />
              Cancel
            </Button>
            <Button
              size="sm"
              class="h-7 px-2.5 text-xs"
              :disabled="!editDraft.trim()"
              @click="submitEdit"
            >
              <Check class="size-3.5" />
              Save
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
          {{ message.content }}
        </div>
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
              <span class="inline-flex items-center text-muted-foreground">
                <Check class="size-3" />
              </span>
            </TooltipTrigger>
            <TooltipContent>Sent</TooltipContent>
          </Tooltip>
        </template>
      </div>
    </div>
  </div>
</template>
