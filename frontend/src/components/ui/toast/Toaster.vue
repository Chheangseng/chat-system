<script setup lang="ts">
import { AlertCircle, CheckCircle2, X } from 'lucide-vue-next'
import { useToast } from '@/composables/useToast'
import { cn } from '@/lib/utils'

const { toasts, dismiss } = useToast()
</script>

<template>
  <Teleport to="body">
    <div
      class="pointer-events-none fixed right-4 bottom-4 z-50 flex w-full max-w-sm flex-col gap-2"
      aria-live="polite"
    >
      <TransitionGroup
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="translate-y-2 opacity-0"
        enter-to-class="translate-y-0 opacity-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="translate-y-0 opacity-100"
        leave-to-class="translate-y-2 opacity-0"
      >
        <div
          v-for="item in toasts"
          :key="item.id"
          role="status"
          :class="
            cn(
              'pointer-events-auto flex items-start gap-3 rounded-lg border p-3.5 shadow-lg',
              item.variant === 'destructive'
                ? 'border-destructive/40 bg-destructive text-destructive-foreground'
                : 'bg-background text-foreground',
            )
          "
        >
          <AlertCircle
            v-if="item.variant === 'destructive'"
            class="mt-0.5 size-4 shrink-0"
          />
          <CheckCircle2 v-else class="mt-0.5 size-4 shrink-0 text-primary" />

          <div class="min-w-0 flex-1 space-y-0.5">
            <p class="text-sm font-medium leading-none">{{ item.title }}</p>
            <p
              v-if="item.description"
              :class="
                cn(
                  'text-xs leading-snug',
                  item.variant === 'destructive'
                    ? 'text-destructive-foreground/90'
                    : 'text-muted-foreground',
                )
              "
            >
              {{ item.description }}
            </p>
          </div>

          <button
            type="button"
            class="rounded-md p-0.5 opacity-70 transition-opacity hover:opacity-100 cursor-pointer"
            aria-label="Dismiss notification"
            @click="dismiss(item.id)"
          >
            <X class="size-3.5" />
          </button>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>
