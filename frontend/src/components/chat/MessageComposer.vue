<script setup lang="ts">
import { Loader2, SendHorizontal } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'

const MAX_CONTENT_LENGTH = 4000

const props = withDefaults(
  defineProps<{
    disabled?: boolean
    isSending?: boolean
    placeholder?: string
  }>(),
  {
    disabled: false,
    isSending: false,
    placeholder: 'Write a message… (Enter to send, Shift+Enter for new line)',
  },
)

const emit = defineEmits<{
  send: [content: string]
}>()

const draft = ref('')

const trimmedLength = computed(() => draft.value.trim().length)
const isTooLong = computed(() => draft.value.length > MAX_CONTENT_LENGTH)
const canSend = computed(
  () => !props.disabled && trimmedLength.value > 0 && !isTooLong.value,
)

function handleSubmit(): void {
  if (!canSend.value) {
    return
  }
  const content = draft.value.trim()
  draft.value = ''
  emit('send', content)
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
    <div class="flex items-end gap-2">
      <Textarea
        v-model="draft"
        rows="1"
        :disabled="disabled"
        :placeholder="placeholder"
        class="max-h-36 min-h-10 resize-none py-2.5"
        aria-label="Message input"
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
