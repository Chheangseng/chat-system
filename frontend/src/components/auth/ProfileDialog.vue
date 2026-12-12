<script setup lang="ts">
import type { UpdateMeRequest, UserDTO } from '@/types/chat'
import { AlertCircle, Loader2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useAuth } from '@/composables/useAuth'
import { useToast } from '@/composables/useToast'
import { ApiError } from '@/types/api'

const props = defineProps<{
  user: UserDTO
}>()

const open = defineModel<boolean>('open', { default: false })

const { updateMeMutation } = useAuth()
const { toast } = useToast()

const name = ref('')
const username = ref('')
const email = ref('')

watch(open, (isOpen) => {
  if (isOpen) {
    name.value = props.user.name ?? ''
    username.value = props.user.username
    email.value = props.user.email
    updateMeMutation.reset()
  }
})

const isPending = computed(() => updateMeMutation.isPending.value)

const errorMessage = computed(() => {
  const err = updateMeMutation.error.value
  return err ? err.message : null
})

const fieldErrors = computed(() => {
  const err = updateMeMutation.error.value
  return err instanceof ApiError ? err.fieldErrors : []
})

const hasChanges = computed(() => {
  return (
    name.value.trim() !== (props.user.name ?? '')
    || username.value.trim() !== props.user.username
    || email.value.trim() !== props.user.email
  )
})

const canSubmit = computed(() => {
  return (
    hasChanges.value
    && username.value.trim().length >= 3
    && email.value.trim().length > 0
    && !isPending.value
  )
})

async function handleSubmit(): Promise<void> {
  if (!canSubmit.value) {
    return
  }
  const payload: UpdateMeRequest = {}
  const nextName = name.value.trim()
  const nextUsername = username.value.trim()
  const nextEmail = email.value.trim()

  if (nextName !== (props.user.name ?? '')) {
    payload.name = nextName
  }
  if (nextUsername !== props.user.username) {
    payload.username = nextUsername
  }
  if (nextEmail !== props.user.email) {
    payload.email = nextEmail
  }

  try {
    await updateMeMutation.mutateAsync(payload)
    open.value = false
    toast({ title: 'Profile updated' })
  }
  catch {
    // Error is rendered inside the dialog.
  }
}
</script>

<template>
  <Dialog
    v-model:open="open"
    title="Edit profile"
    description="Update your display name, username, or email."
  >
    <form class="space-y-3" @submit.prevent="handleSubmit">
      <div
        v-if="errorMessage"
        class="space-y-1 rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive"
        role="alert"
      >
        <div class="flex items-center gap-1.5 font-medium">
          <AlertCircle class="size-3.5 shrink-0" />
          <span>{{ errorMessage }}</span>
        </div>
        <ul v-if="fieldErrors.length > 0" class="list-disc pl-5 text-[11px]">
          <li v-for="fe in fieldErrors" :key="`${fe.field}-${fe.tag}`">
            <span class="font-medium">{{ fe.field }}</span>: {{ fe.message }}
          </li>
        </ul>
      </div>

      <label class="block space-y-1">
        <span class="text-xs font-medium">Display name</span>
        <Input
          v-model="name"
          type="text"
          placeholder="Your name"
          maxlength="100"
        />
      </label>

      <label class="block space-y-1">
        <span class="text-xs font-medium">Username</span>
        <Input
          v-model="username"
          type="text"
          minlength="3"
          maxlength="50"
          required
        />
      </label>

      <label class="block space-y-1">
        <span class="text-xs font-medium">Email</span>
        <Input
          v-model="email"
          type="email"
          maxlength="255"
          required
        />
      </label>

      <div class="flex justify-end gap-2 pt-1">
        <Button type="button" variant="outline" size="sm" @click="open = false">
          Cancel
        </Button>
        <Button type="submit" size="sm" :disabled="!canSubmit">
          <Loader2 v-if="isPending" class="size-3.5 animate-spin" />
          Save changes
        </Button>
      </div>
    </form>
  </Dialog>
</template>
