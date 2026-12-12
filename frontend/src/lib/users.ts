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

/** Human label for a user ID; falls back to a short ID when the username isn't known. */
export function userLabel(
  id: string,
  currentUser?: { id: string, username: string } | null,
): string {
  if (currentUser && id === currentUser.id) {
    return `${currentUser.username} (you)`
  }
  return `User ${shortId(id)}`
}

/** Display name for a room; direct rooms show the other member when members are known. */
export function roomLabel(
  room: { id: string, type: string, name?: string, members?: { user_id: string }[] },
  currentUserId?: string,
): string {
  if (room.name) {
    return room.name
  }
  if (room.type === 'direct') {
    const other = room.members?.find(m => m.user_id !== currentUserId)
    return other ? `DM · User ${shortId(other.user_id)}` : `Direct ${shortId(room.id)}`
  }
  return `Room ${shortId(room.id)}`
}

export function errorMessage(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback
}
