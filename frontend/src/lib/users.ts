import type { PublicUserDTO } from '@/types/chat'

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export function isUuid(value: string): boolean {
  return UUID_RE.test(value.trim())
}

/** Split a free-form list of IDs (commas, spaces, new lines) into unique trimmed values. */
export function parseIdList(raw: string): string[] {
  return [...new Set(raw.split(/[\s,;]+/).map(s => s.trim()).filter(Boolean))]
}

export function shortId(id: string): string {
  return id.slice(0, 8)
}

export function publicUserDisplayName(user: Pick<PublicUserDTO, 'id' | 'name' | 'email'>): string {
  return user.name?.trim() || user.email || `User ${shortId(user.id)}`
}

/** Human label for a user ID; falls back to a short ID when the user isn't known. */
export function userLabel(
  id: string,
  currentUser?: { id: string, username: string, name?: string } | null,
  usersById?: Record<string, PublicUserDTO>,
): string {
  if (currentUser && id === currentUser.id) {
    const display = currentUser.name?.trim() || currentUser.username
    return `${display} (you)`
  }
  const known = usersById?.[id]
  if (known) {
    return publicUserDisplayName(known)
  }
  return `User ${shortId(id)}`
}

/** Display name for a room; direct rooms show the other member when members are known. */
export function roomLabel(
  room: { id: string, type: string, name?: string, members?: { user_id: string }[] },
  currentUserId?: string,
  usersById?: Record<string, PublicUserDTO>,
): string {
  if (room.name) {
    return room.name
  }
  if (room.type === 'direct') {
    const other = room.members?.find(m => m.user_id !== currentUserId)
    if (other) {
      const known = usersById?.[other.user_id]
      if (known) {
        return publicUserDisplayName(known)
      }
      return `DM · User ${shortId(other.user_id)}`
    }
    return `Direct ${shortId(room.id)}`
  }
  return `Room ${shortId(room.id)}`
}

export function errorMessage(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback
}
