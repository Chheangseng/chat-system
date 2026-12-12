import type { InfiniteData } from '@tanstack/vue-query'
import type { MaybeRefOrGetter } from 'vue'
import type { CursorData } from '@/types/api'
import type { RoomDTO, RoomFilterType } from '@/types/chat'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, onScopeDispose, ref, toValue, watch } from 'vue'
import {
  createDirectRoom,
  createGroupRoom,
  fetchRoom,
  fetchRooms,
  leaveRoom,
  removeMember,
} from '@/api/rooms'

const ROOMS_PAGE_SIZE = 50

export const roomKeys = {
  all: ['rooms'] as const,
  listPrefix: ['rooms', 'list'] as const,
  list: (q = '', type: RoomFilterType = 'all') => ['rooms', 'list', q, type] as const,
  detail: (roomId: string) => ['rooms', 'detail', roomId] as const,
  invites: (roomId: string) => ['rooms', 'invites', roomId] as const,
}

type RoomPages = InfiniteData<CursorData<RoomDTO>, string | undefined>

export function useRooms(
  enabled: MaybeRefOrGetter<boolean> = true,
  searchQuery: MaybeRefOrGetter<string> = '',
  roomType: MaybeRefOrGetter<RoomFilterType> = 'all',
) {
  const queryClient = useQueryClient()
  const debouncedQuery = ref(toValue(searchQuery).trim())
  let timer: ReturnType<typeof setTimeout> | null = null

  watch(
    () => toValue(searchQuery),
    (val) => {
      if (timer) {
        clearTimeout(timer)
      }
      timer = setTimeout(() => {
        debouncedQuery.value = val.trim()
      }, 200)
    },
  )

  onScopeDispose(() => {
    if (timer) {
      clearTimeout(timer)
    }
  })

  const activeType = computed<RoomFilterType>(() => toValue(roomType) || 'all')

  const query = useInfiniteQuery({
    queryKey: computed(() => roomKeys.list(debouncedQuery.value, activeType.value)),
    queryFn: ({ pageParam, signal }) =>
      fetchRooms({
        q: debouncedQuery.value || undefined,
        type: activeType.value,
        before: pageParam,
        limit: ROOMS_PAGE_SIZE,
        signal,
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: lastPage => (lastPage.hasMore ? lastPage.nextCursor : undefined),
    enabled: computed(() => toValue(enabled)),
    staleTime: 30_000,
  })

  const rooms = computed<RoomDTO[]>(() => {
    const seen = new Set<string>()
    const out: RoomDTO[] = []
    for (const page of query.data.value?.pages ?? []) {
      for (const room of page.items) {
        if (!seen.has(room.id)) {
          seen.add(room.id)
          out.push(room)
        }
      }
    }
    return out
  })

  function invalidateRooms(): void {
    void queryClient.invalidateQueries({ queryKey: roomKeys.all })
  }

  /** Optimistically drop a room from the cached list (after leaving or being removed). */
  function removeRoomFromCache(roomId: string): void {
    queryClient.setQueriesData<RoomPages>({ queryKey: roomKeys.listPrefix }, (data) => {
      if (!data) {
        return data
      }
      return {
        ...data,
        pages: data.pages.map(page => ({
          ...page,
          items: page.items.filter(room => room.id !== roomId),
        })),
      }
    })
    queryClient.removeQueries({ queryKey: roomKeys.detail(roomId) })
    queryClient.removeQueries({ queryKey: roomKeys.invites(roomId) })
  }

  const createGroupMutation = useMutation<RoomDTO, Error, { name: string, inviteeIds?: string[] }>({
    mutationFn: ({ name, inviteeIds }) =>
      createGroupRoom({
        name: name.trim(),
        invitee_ids: inviteeIds && inviteeIds.length > 0 ? inviteeIds : undefined,
      }),
    onSuccess: invalidateRooms,
  })

  const createDirectMutation = useMutation<RoomDTO, Error, { targetUserId: string }>({
    mutationFn: ({ targetUserId }) => createDirectRoom(targetUserId.trim()),
    onSuccess: invalidateRooms,
  })

  const leaveMutation = useMutation<unknown, Error, { roomId: string }>({
    mutationFn: ({ roomId }) => leaveRoom(roomId),
    onSuccess: (_data, { roomId }) => {
      removeRoomFromCache(roomId)
      invalidateRooms()
    },
  })

  const removeMemberMutation = useMutation<unknown, Error, { roomId: string, userId: string }>({
    mutationFn: ({ roomId, userId }) => removeMember(roomId, userId),
    onSuccess: (_data, { roomId }) => {
      void queryClient.invalidateQueries({ queryKey: roomKeys.detail(roomId) })
    },
  })

  return {
    ...query,
    rooms,
    removeRoomFromCache,
    invalidateRooms,
    createGroupMutation,
    createDirectMutation,
    leaveMutation,
    removeMemberMutation,
  }
}

export function useRoomDetail(roomId: MaybeRefOrGetter<string | null | undefined>) {
  return useQuery<RoomDTO, Error>({
    queryKey: computed(() => roomKeys.detail(toValue(roomId) ?? '')),
    queryFn: ({ signal }) => fetchRoom(toValue(roomId) as string, signal),
    enabled: computed(() => Boolean(toValue(roomId))),
    staleTime: 15_000,
  })
}
