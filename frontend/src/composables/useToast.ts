import { readonly, ref } from 'vue'

export type ToastVariant = 'default' | 'destructive'

export interface ToastItem {
  id: string
  title: string
  description?: string
  variant: ToastVariant
}

export interface ToastOptions {
  title: string
  description?: string
  variant?: ToastVariant
  durationMs?: number
}

const toasts = ref<ToastItem[]>([])
const timers = new Map<string, ReturnType<typeof setTimeout>>()

function dismiss(id: string): void {
  const timer = timers.get(id)
  if (timer) {
    clearTimeout(timer)
    timers.delete(id)
  }
  toasts.value = toasts.value.filter(t => t.id !== id)
}

function toast(options: ToastOptions): string {
  const id = crypto.randomUUID()
  const item: ToastItem = {
    id,
    title: options.title,
    description: options.description,
    variant: options.variant ?? 'default',
  }

  toasts.value = [...toasts.value, item]

  const durationMs = options.durationMs ?? 4500
  if (durationMs > 0) {
    const timer = setTimeout(() => {
      dismiss(id)
    }, durationMs)
    timers.set(id, timer)
  }

  return id
}

export function useToast() {
  return {
    toasts: readonly(toasts),
    toast,
    dismiss,
  }
}
