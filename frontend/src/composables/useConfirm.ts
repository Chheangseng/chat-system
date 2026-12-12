import { ref } from 'vue'

export interface ConfirmOptions {
  title: string
  description?: string
  confirmLabel?: string
  destructive?: boolean
}

interface ConfirmState extends ConfirmOptions {
  open: boolean
}

const state = ref<ConfirmState>({ open: false, title: '' })
let resolver: ((value: boolean) => void) | null = null

function settle(value: boolean): void {
  state.value = { ...state.value, open: false }
  resolver?.(value)
  resolver = null
}

/** Ask the user to confirm an action. Resolves to true when confirmed. */
function confirm(options: ConfirmOptions): Promise<boolean> {
  resolver?.(false)
  state.value = { ...options, open: true }
  return new Promise<boolean>((resolve) => {
    resolver = resolve
  })
}

export function useConfirm() {
  return { state, confirm, settle }
}
