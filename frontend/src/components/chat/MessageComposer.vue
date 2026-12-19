<script setup lang="ts">
import type { AttachmentDTO, ChatMessage } from '@/types/chat'
import { Loader2, Paperclip, Reply, SendHorizontal, X } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { uploadAttachment } from '@/api/attachments'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { useToast } from '@/composables/useToast'

const MAX_CONTENT_LENGTH = 4000

const props = withDefaults(
  defineProps<{
    roomId?: string
    disabled?: boolean
    isSending?: boolean
    placeholder?: string
    replyTo?: ChatMessage | null
  }>(),
  {
    roomId: '',
    disabled: false,
    isSending: false,
    placeholder: 'Write a message… (Enter to send, Shift+Enter for new line)',
    replyTo: null,
  },
)

const emit = defineEmits<{
  send: [payload: { content: string; replyToId?: string; attachments?: AttachmentDTO[] }]
  cancelReply: []
  typing: [isTyping: boolean]
}>()

const { toast } = useToast()
const draft = ref('')
const pendingAttachments = ref<AttachmentDTO[]>([])
const isUploading = ref(false)
const fileInputRef = ref<HTMLInputElement | null>(null)
let typingTimer: ReturnType<typeof setTimeout> | null = null
let isTyping = false

const trimmedLength = computed(() => draft.value.trim().length)
const isTooLong = computed(() => draft.value.length > MAX_CONTENT_LENGTH)
const canSend = computed(
  () =>
    !props.disabled
    && !isUploading.value
    && !isTooLong.value
    && (trimmedLength.value > 0 || pendingAttachments.value.length > 0),
)

function notifyTyping(): void {
  if (props.disabled) {
    return
  }
  if (!isTyping) {
    isTyping = true
    emit('typing', true)
  }
  if (typingTimer) {
    clearTimeout(typingTimer)
  }
  typingTimer = setTimeout(() => {
    stopTyping()
  }, 3000)
}

function stopTyping(): void {
  if (typingTimer) {
    clearTimeout(typingTimer)
    typingTimer = null
  }
  if (isTyping) {
    isTyping = false
    emit('typing', false)
  }
}

function triggerFilePicker(): void {
  fileInputRef.value?.click()
}

async function handleFileSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const files = input.files ? Array.from(input.files) : []
  input.value = ''
  if (!files.length || !props.roomId) {
    return
  }

  isUploading.value = true
  try {
    for (const file of files) {
      const uploaded = await uploadAttachment(props.roomId, file)
      pendingAttachments.value = [...pendingAttachments.value, uploaded]
    }
  }
  catch (err) {
    toast({
      title: 'Upload failed',
      description: err instanceof Error ? err.message : 'Could not upload file',
      variant: 'destructive',
    })
  }
  finally {
    isUploading.value = false
  }
}

function removeAttachment(id: string): void {
  pendingAttachments.value = pendingAttachments.value.filter(a => a.id !== id)
}

function handleSubmit(): void {
  if (!canSend.value) {
    return
  }
  const content = draft.value.trim()
  const attachments = pendingAttachments.value.length > 0 ? [...pendingAttachments.value] : undefined
  const replyToId = props.replyTo?.id
  draft.value = ''
  pendingAttachments.value = []
  stopTyping()
  emit('send', { content, replyToId, attachments })
  if (replyToId) {
    emit('cancelReply')
  }
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
    event.preventDefault()
    handleSubmit()
  }
}
</script>

<template>
  <form
    class="border-t bg-background px-4 py-3"
    @submit.prevent="handleSubmit"
  >
    <!-- Reply banner -->
    <div
      v-if="replyTo"
      class="mb-2 flex items-center justify-between gap-2 rounded-md border-l-2 border-primary bg-muted/60 px-2.5 py-1.5 text-xs"
    >
      <div class="flex min-w-0 items-center gap-1.5">
        <Reply class="size-3.5 shrink-0 text-primary" />
        <span class="font-medium">Replying to {{ replyTo.sender_name || 'message' }}:</span>
        <span class="truncate text-muted-foreground">{{ replyTo.content }}</span>
      </div>
      <Button type="button" variant="ghost" size="icon-sm" class="size-5" @click="emit('cancelReply')">
        <X class="size-3" />
      </Button>
    </div>

    <!-- Pending uploaded attachments -->
    <div v-if="pendingAttachments.length > 0" class="mb-2 flex flex-wrap gap-1.5">
      <div
        v-for="att in pendingAttachments"
        :key="att.id"
        class="flex items-center gap-1.5 rounded-md border bg-muted/40 px-2 py-1 text-xs"
      >
        <Paperclip class="size-3 text-muted-foreground" />
        <span class="max-w-40 truncate">{{ att.filename }}</span>
        <button
          type="button"
          class="cursor-pointer rounded-full p-0.5 hover:bg-muted"
          aria-label="Remove attachment"
          @click="removeAttachment(att.id)"
        >
          <X class="size-3" />
        </button>
      </div>
    </div>

    <div class="flex items-end gap-2">
      <input
        ref="fileInputRef"
        type="file"
        class="hidden"
        multiple
        @change="handleFileSelected"
      />
      <Button
        type="button"
        variant="ghost"
        size="icon"
        :disabled="disabled || isUploading || !roomId"
        aria-label="Attach file"
        @click="triggerFilePicker"
      >
        <Loader2 v-if="isUploading" class="size-4 animate-spin" />
        <Paperclip v-else class="size-4" />
      </Button>
      <Textarea
        v-model="draft"
        rows="1"
        :disabled="disabled"
        :placeholder="placeholder"
        class="max-h-36 min-h-10 resize-none py-2.5"
        aria-label="Message input"
        @input="notifyTyping"
        @blur="stopTyping"
        @keydown="handleKeydown"
      />
      <Button
        type="submit"
        size="icon"
        :disabled="!canSend"
        aria-label="Send message"
      >
        <Loader2 v-if="isSending" class="size-4 animate-spin" />
        <SendHorizontal v-else class="size-4" />
      </Button>
    </div>

    <div
      v-if="draft.length > MAX_CONTENT_LENGTH * 0.85"
      class="mt-1 flex justify-end text-[11px]"
      :class="isTooLong ? 'text-destructive font-medium' : 'text-muted-foreground'"
    >
      {{ draft.length }} / {{ MAX_CONTENT_LENGTH }}
    </div>
  </form>
</template>
