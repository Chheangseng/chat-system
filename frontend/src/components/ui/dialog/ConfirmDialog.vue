<script setup lang="ts">
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/ui/dialog'
import { useConfirm } from '@/composables/useConfirm'

const { state, settle } = useConfirm()

const open = computed({
  get: () => state.value.open,
  set: (value: boolean) => {
    if (!value) {
      settle(false)
    }
  },
})
</script>

<template>
  <Dialog v-model:open="open" :title="state.title" :description="state.description">
    <div class="flex justify-end gap-2">
      <Button variant="outline" size="sm" @click="settle(false)">
        Cancel
      </Button>
      <Button
        :variant="state.destructive ? 'destructive' : 'default'"
        size="sm"
        @click="settle(true)"
      >
        {{ state.confirmLabel ?? 'Confirm' }}
      </Button>
    </div>
  </Dialog>
</template>
