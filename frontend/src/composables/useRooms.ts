import type { MaybeRefOrGetter } from 'vue'
import type { CursorData } from '@/types/api'
import type { RoomDTO } from '@/types/chat'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, toValue } from 'vue'
import { createDirectRoom, createGroupRoom, fetchRooms } from '@/api/rooms'

export const roomKeys = {
  all: ['rooms'] as const,
}

export function useRooms(enabled: MaybeRefOrGetter<boolean> = true) {
  const queryClient = useQueryClient()

  const query = useQuery<CursorData<RoomDTO>, Error>({
    queryKey: roomKeys.all,
    queryFn: ({ signal }) => fetchRooms({ limit: 50, signal }),
    enabled: computed(() => toValue(enabled)),
    staleTime: 30_000,
  })

  const rooms = computed<RoomDTO[]>(() => query.data.value?.items ?? [])

  const createGroupMutation = useMutation<RoomDTO, Error, { name: string }>({
    mutationFn: ({ name }) => createGroupRoom({ name: name.trim() }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: roomKeys.all })
    },
  })

  const createDirectMutation = useMutation<RoomDTO, Error, { targetUserId: string }>({
    mutationFn: ({ targetUserId }) => createDirectRoom(targetUserId.trim()),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: roomKeys.all })
    },
  })

  return {
    ...query,
    rooms,
    createGroupMutation,
    createDirectMutation,
  }
}
