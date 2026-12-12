<script setup lang="ts">
import { Loader2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { isUuid, parseIdList } from '@/lib/users'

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
const rawInvitees = ref('')

watch(open, (isOpen) => {
  if (isOpen) {
    name.value = ''
    rawInvitees.value = ''
  }
})

const inviteeIds = computed(() =>
  parseIdList(rawInvitees.value).filter(id => id.toLowerCase() !== props.currentUserId.toLowerCase()),
)
const invalidIds = computed(() => inviteeIds.value.filter(id => !isUuid(id)))

const validationError = computed(() => {
  if (invalidIds.value.length > 0) {
    return `Not a valid user ID: ${invalidIds.value.slice(0, 3).join(', ')}${invalidIds.value.length > 3 ? '…' : ''}`
  }
  if (inviteeIds.value.length > MAX_INVITEES) {
    return `You can invite at most ${MAX_INVITEES} users at once.`
  }
  return null
})

const canSubmit = computed(
  () => name.value.trim().length > 0 && !validationError.value && !props.isPending,
)

function handleSubmit(): void {
  if (!canSubmit.value) {
    return
  }
  emit('submit', { name: name.value.trim(), inviteeIds: inviteeIds.value })
}
</script>

<template>
  <Dialog
    v-model:open="open"
    title="New group"
    description="Create a group room. Invited users get an invite they can accept."
  >
    <form class="space-y-3" @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label for="group-name" class="text-xs font-medium">Group name</label>
        <Input id="group-name" v-model="name" maxlength="100" placeholder="e.g. Weekend plans" required />
      </div>
      <div class="space-y-1.5">
        <label for="group-invitees" class="text-xs font-medium">
          Invite users <span class="font-normal text-muted-foreground">(optional, user IDs separated by commas or new lines)</span>
        </label>
        <Textarea
          id="group-invitees"
          v-model="rawInvitees"
          rows="3"
          class="font-mono text-xs"
          placeholder="3f2c9a1e-…"
        />
        <p v-if="validationError" class="text-xs text-destructive">
          {{ validationError }}
        </p>
        <p v-else-if="inviteeIds.length" class="text-xs text-muted-foreground">
          {{ inviteeIds.length }} user{{ inviteeIds.length === 1 ? '' : 's' }} will be invited.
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
