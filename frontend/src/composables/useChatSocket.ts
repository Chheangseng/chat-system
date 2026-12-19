import type { RealtimeEvent } from '@/types/chat'
import { onScopeDispose, ref } from 'vue'
import { issueWSTicket } from '@/api/auth'
import { getAuthToken } from '@/api/client'

export type SocketStatus = 'disconnected' | 'connecting' | 'connected' | 'error'

export interface UseChatSocketOptions {
  wsUrl?: string
  autoReconnect?: boolean
  onEvent?: (event: RealtimeEvent) => void
  onReconnect?: () => void
}

export function useChatSocket(options: UseChatSocketOptions = {}) {
  const status = ref<SocketStatus>('disconnected')
  const lastError = ref<string | null>(null)

  let socket: WebSocket | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let heartbeatTimer: ReturnType<typeof setInterval> | null = null
  let reconnectAttempt = 0
  let hasConnectedOnce = false
  let manuallyClosed = false
  let connectingTicket = false

  function resolveUrl(ticket: string): string {
    const base =
      options.wsUrl
      ?? (import.meta.env.VITE_WS_URL as string | undefined)
      ?? `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}/ws`

    const url = new URL(base, window.location.origin)
    url.searchParams.set('ticket', ticket)
    return url.toString()
  }

  function clearTimers(): void {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
    if (heartbeatTimer !== null) {
      clearInterval(heartbeatTimer)
      heartbeatTimer = null
    }
  }

  function scheduleReconnect(): void {
    if (manuallyClosed || !(options.autoReconnect ?? true) || !getAuthToken()) {
      return
    }
    const delayMs = Math.min(1000 * 2 ** reconnectAttempt, 15_000)
    reconnectAttempt += 1
    reconnectTimer = setTimeout(() => {
      void connect()
    }, delayMs)
  }

  async function connect(): Promise<void> {
    if (!getAuthToken()) {
      status.value = 'disconnected'
      return
    }

    clearTimers()
    manuallyClosed = false

    if (connectingTicket || (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING))) {
      return
    }

    status.value = 'connecting'
    lastError.value = null
    connectingTicket = true

    let ticket: string
    try {
      const res = await issueWSTicket()
      ticket = res.ticket
    }
    catch (err) {
      connectingTicket = false
      status.value = 'error'
      lastError.value = err instanceof Error ? err.message : 'Could not acquire WebSocket ticket'
      scheduleReconnect()
      return
    }
    connectingTicket = false

    if (manuallyClosed) {
      return
    }

    const ws = new WebSocket(resolveUrl(ticket))
    socket = ws

    ws.onopen = () => {
      const isReconnect = hasConnectedOnce
      hasConnectedOnce = true
      status.value = 'connected'
      reconnectAttempt = 0

      // Refresh Redis presence TTL every 30s.
      heartbeatTimer = setInterval(() => {
        sendRaw('presence.ping', {})
      }, 30_000)

      if (isReconnect) {
        options.onReconnect?.()
      }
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
      if (heartbeatTimer !== null) {
        clearInterval(heartbeatTimer)
        heartbeatTimer = null
      }
      status.value = 'disconnected'
      scheduleReconnect()
    }
  }

  function disconnect(): void {
    manuallyClosed = true
    clearTimers()
    if (socket) {
      socket.close()
      socket = null
    }
    status.value = 'disconnected'
  }

  function sendRaw(type: string, payload: unknown): boolean {
    if (!socket || socket.readyState !== WebSocket.OPEN) {
      return false
    }
    socket.send(JSON.stringify({ type, payload }))
    return true
  }

  function sendMessage(roomId: string, content: string, clientMsgId?: string, replyToId?: string, attachmentIds?: string[]): boolean {
    return sendRaw('message.send', {
      room_id: roomId,
      content,
      client_msg_id: clientMsgId,
      reply_to_id: replyToId,
      attachment_ids: attachmentIds,
    })
  }

  function sendTyping(roomId: string, typing: boolean): boolean {
    return sendRaw(typing ? 'typing.start' : 'typing.stop', { room_id: roomId })
  }

  function sendReceipt(roomId: string, kind: 'delivered' | 'read', seq: number): boolean {
    return sendRaw(kind === 'read' ? 'receipt.read' : 'receipt.delivered', {
      room_id: roomId,
      seq,
    })
  }

  function requestSync(roomId: string, lastSeenSeq: number): boolean {
    return sendRaw('sync.request', {
      room_id: roomId,
      last_seen_seq: lastSeenSeq,
    })
  }

  function subscribeRoom(roomId: string): boolean {
    return sendRaw('room.subscribe', { room_id: roomId })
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
    sendTyping,
    sendReceipt,
    requestSync,
    subscribeRoom,
  }
}
