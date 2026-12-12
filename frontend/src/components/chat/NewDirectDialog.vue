<script setup lang="ts">
import { Loader2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { isUuid } from '@/lib/users'

const props = defineProps<{
  isPending: boolean
  currentUserId: string
}>()

const emit = defineEmits<{
  submit: [payload: { targetUserId: string }]
}>()

const open = defineModel<boolean>('open', { default: false })

const targetUserId = ref('')

watch(open, (isOpen) => {
  if (isOpen) {
    targetUserId.value = ''
  }
})

const trimmed = computed(() => targetUserId.value.trim())

const validationError = computed(() => {
  if (!trimmed.value) {
    return null
  }
  if (!isUuid(trimmed.value)) {
    return 'That doesn\'t look like a user ID.'
  }
  if (trimmed.value.toLowerCase() === props.currentUserId.toLowerCase()) {
    return 'You can\'t start a direct message with yourself.'
  }
  return null
})

const canSubmit = computed(() => Boolean(trimmed.value) && !validationError.value && !props.isPending)

function handleSubmit(): void {
  if (canSubmit.value) {
    emit('submit', { targetUserId: trimmed.value })
  }
}
</script>

<template>
  <Dialog
    v-model:open="open"
    title="New direct message"
    description="Paste the other person's user ID. They can find it with “Copy my ID” in their sidebar."
  >
    <form class="space-y-3" @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label for="direct-user" class="text-xs font-medium">User ID</label>
        <Input
          id="direct-user"
          v-model="targetUserId"
          class="font-mono text-xs"
          placeholder="3f2c9a1e-…"
          required
        />
        <p v-if="validationError" class="text-xs text-destructive">
          {{ validationError }}
        </p>
      </div>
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
