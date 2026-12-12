<script setup lang="ts">
import type { InviteDTO } from '@/types/chat'
import { Check, ChevronDown, ChevronRight, Loader2, Mail, X } from 'lucide-vue-next'
import { ref } from 'vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { usePendingInvites } from '@/composables/useInvites'
import { useToast } from '@/composables/useToast'
import { errorMessage, shortId } from '@/lib/users'

const emit = defineEmits<{
  joined: [roomId: string]
}>()

const { toast } = useToast()
const {
  invites,
  isPending: isLoading,
  hasNextPage,
  isFetchingNextPage,
  fetchNextPage,
  acceptMutation,
  declineMutation,
} = usePendingInvites()

const expanded = ref(true)
const busyId = ref<string | null>(null)

async function accept(invite: InviteDTO): Promise<void> {
  busyId.value = invite.id
  try {
    await acceptMutation.mutateAsync({ inviteId: invite.id })
    toast({ title: 'Invite accepted', description: 'You joined the room.' })
    emit('joined', invite.room_id)
  }
  catch (err) {
    toast({ title: 'Could not accept invite', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
  finally {
    busyId.value = null
  }
}

async function decline(invite: InviteDTO): Promise<void> {
  busyId.value = invite.id
  try {
    await declineMutation.mutateAsync({ inviteId: invite.id })
    toast({ title: 'Invite declined' })
  }
  catch (err) {
    toast({ title: 'Could not decline invite', description: errorMessage(err, 'Please try again.'), variant: 'destructive' })
  }
  finally {
    busyId.value = null
  }
}

function relativeTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'short' }).format(date)
}
</script>

<template>
  <section v-if="!isLoading && invites.length > 0" class="border-b bg-background/60">
    <button
      type="button"
      class="flex w-full cursor-pointer items-center gap-1.5 px-3 py-2 text-xs font-semibold tracking-wide text-muted-foreground uppercase hover:bg-accent/50"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
    >
      <ChevronDown v-if="expanded" class="size-3.5" />
      <ChevronRight v-else class="size-3.5" />
      <Mail class="size-3.5" />
      Pending invites
      <Badge class="ml-auto h-4 min-w-4 px-1 text-[10px]">
        {{ invites.length }}{{ hasNextPage ? '+' : '' }}
      </Badge>
    </button>

    <ul v-if="expanded" class="max-h-56 space-y-1 overflow-y-auto px-2 pb-2">
      <li
        v-for="invite in invites"
        :key="invite.id"
        class="rounded-md border bg-background px-2.5 py-2 text-xs"
      >
        <p class="truncate">
          <span class="font-medium">User {{ shortId(invite.inviter_id) }}</span>
          invited you to room
          <span class="font-mono">{{ shortId(invite.room_id) }}</span>
        </p>
        <div class="mt-1.5 flex items-center justify-between gap-2">
          <span class="text-[10px] text-muted-foreground">{{ relativeTime(invite.created_at) }}</span>
          <div class="flex gap-1">
            <Button
              size="sm"
              variant="outline"
              class="h-6 px-2 text-[11px]"
              :disabled="busyId === invite.id"
              @click="decline(invite)"
            >
              <X class="size-3" />
              Decline
            </Button>
            <Button
              size="sm"
              class="h-6 px-2 text-[11px]"
              :disabled="busyId === invite.id"
              @click="accept(invite)"
            >
              <Loader2 v-if="busyId === invite.id" class="size-3 animate-spin" />
              <Check v-else class="size-3" />
              Accept
            </Button>
          </div>
        </div>
      </li>
      <li v-if="hasNextPage">
        <Button
          variant="ghost"
          size="sm"
          class="h-7 w-full text-xs"
          :disabled="isFetchingNextPage"
          @click="fetchNextPage()"
        >
          <Loader2 v-if="isFetchingNextPage" class="size-3 animate-spin" />
          Load more invites
        </Button>
      </li>
    </ul>
  </section>
</template>
