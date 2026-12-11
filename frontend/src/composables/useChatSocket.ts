import type { RealtimeEvent } from '@/types/chat'
import { onScopeDispose, ref } from 'vue'
import { getAuthToken } from '@/api/client'

export type SocketStatus = 'disconnected' | 'connecting' | 'connected' | 'error'

export interface UseChatSocketOptions {
  wsUrl?: string
  autoReconnect?: boolean
  onEvent?: (event: RealtimeEvent) => void
}

export function useChatSocket(options: UseChatSocketOptions = {}) {
  const status = ref<SocketStatus>('disconnected')
  const lastError = ref<string | null>(null)

  let socket: WebSocket | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectAttempt = 0
  let manuallyClosed = false

  function resolveUrl(token: string): string {
    const base =
      options.wsUrl
      ?? (import.meta.env.VITE_WS_URL as string | undefined)
      ?? `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}/ws`

    const url = new URL(base, window.location.origin)
    url.searchParams.set('token', token)
    return url.toString()
  }

  function clearReconnectTimer(): void {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  function connect(): void {
    const token = getAuthToken()
    if (!token) {
      status.value = 'disconnected'
      return
    }

    clearReconnectTimer()
    manuallyClosed = false

    if (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)) {
      return
    }

    status.value = 'connecting'
    lastError.value = null

    const ws = new WebSocket(resolveUrl(token))
    socket = ws

    ws.onopen = () => {
      status.value = 'connected'
      reconnectAttempt = 0
    }

    ws.onmessage = (msgEvent: MessageEvent<string>) => {
      try {
        const parsed = JSON.parse(msgEvent.data) as RealtimeEvent
        options.onEvent?.(parsed)
      }
      catch {
        // Ignore malformed server frames.
      }
    }

    ws.onerror = () => {
      status.value = 'error'
      lastError.value = 'WebSocket connection error'
    }

    ws.onclose = () => {
      if (socket === ws) {
        socket = null
      }
      status.value = 'disconnected'

      if (!manuallyClosed && (options.autoReconnect ?? true)) {
        const delayMs = Math.min(1000 * 2 ** reconnectAttempt, 15_000)
        reconnectAttempt += 1
        reconnectTimer = setTimeout(() => {
          connect()
        }, delayMs)
      }
    }
  }

  function disconnect(): void {
    manuallyClosed = true
    clearReconnectTimer()
    if (socket) {
      socket.close()
      socket = null
    }
    status.value = 'disconnected'
  }

  function sendMessage(roomId: string, content: string): boolean {
    if (!socket || socket.readyState !== WebSocket.OPEN) {
      return false
    }
    socket.send(
      JSON.stringify({
        type: 'message.send',
        payload: {
          room_id: roomId,
          content,
        },
      }),
    )
    return true
  }

  onScopeDispose(() => {
    disconnect()
  })

  return {
    status,
    lastError,
    connect,
    disconnect,
    sendMessage,
  }
}
