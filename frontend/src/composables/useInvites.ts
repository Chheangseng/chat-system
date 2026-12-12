import type { InfiniteData } from '@tanstack/vue-query'
import type { MaybeRefOrGetter } from 'vue'
import type { CursorData } from '@/types/api'
import type { InviteDTO } from '@/types/chat'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/vue-query'
import { computed, toValue } from 'vue'
import {
  acceptInvite,
  createInvite,
  declineInvite,
  fetchPendingInvites,
  fetchRoomInvites,
  revokeInvite,
} from '@/api/invites'
import { roomKeys } from './useRooms'

const INVITES_PAGE_SIZE = 25

export const inviteKeys = {
  pending: ['invites', 'pending'] as const,
}

type InvitePages = InfiniteData<CursorData<InviteDTO>, string | undefined>

function flattenInvites(data: InfiniteData<CursorData<InviteDTO>, unknown> | undefined): InviteDTO[] {
  const seen = new Set<string>()
  const out: InviteDTO[] = []
  for (const page of data?.pages ?? []) {
    for (const invite of page.items) {
      if (!seen.has(invite.id)) {
        seen.add(invite.id)
        out.push(invite)
      }
    }
  }
  return out
}

export function usePendingInvites(enabled: MaybeRefOrGetter<boolean> = true) {
  const queryClient = useQueryClient()

  const query = useInfiniteQuery({
    queryKey: inviteKeys.pending,
    queryFn: ({ pageParam, signal }) =>
      fetchPendingInvites({ before: pageParam, limit: INVITES_PAGE_SIZE, signal }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: lastPage => (lastPage.hasMore ? lastPage.nextCursor : undefined),
    enabled: computed(() => toValue(enabled)),
    staleTime: 30_000,
  })

  const invites = computed(() => flattenInvites(query.data.value))

  function dropInvite(inviteId: string): void {
    queryClient.setQueryData<InvitePages>(inviteKeys.pending, (data) => {
      if (!data) {
        return data
      }
      return {
        ...data,
        pages: data.pages.map(page => ({
          ...page,
          items: page.items.filter(invite => invite.id !== inviteId),
        })),
      }
    })
  }

  function refreshPending(): void {
    void queryClient.invalidateQueries({ queryKey: inviteKeys.pending })
  }

  const acceptMutation = useMutation<InviteDTO, Error, { inviteId: string }>({
    mutationFn: ({ inviteId }) => acceptInvite(inviteId),
    onSuccess: (_invite, { inviteId }) => {
      dropInvite(inviteId)
      void queryClient.invalidateQueries({ queryKey: roomKeys.all })
    },
    onError: refreshPending,
  })

  const declineMutation = useMutation<InviteDTO, Error, { inviteId: string }>({
    mutationFn: ({ inviteId }) => declineInvite(inviteId),
    onSuccess: (_invite, { inviteId }) => dropInvite(inviteId),
    onError: refreshPending,
  })

  return {
    ...query,
    invites,
    refreshPending,
    acceptMutation,
    declineMutation,
  }
}

export function useRoomInvites(
  roomId: MaybeRefOrGetter<string | null | undefined>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const queryClient = useQueryClient()

  const query = useInfiniteQuery({
    queryKey: computed(() => roomKeys.invites(toValue(roomId) ?? '')),
    queryFn: ({ pageParam, signal }) =>
      fetchRoomInvites(toValue(roomId) as string, {
        before: pageParam,
        limit: INVITES_PAGE_SIZE,
        signal,
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: lastPage => (lastPage.hasMore ? lastPage.nextCursor : undefined),
    enabled: computed(() => Boolean(toValue(roomId)) && toValue(enabled)),
    staleTime: 15_000,
  })

  const invites = computed(() => flattenInvites(query.data.value))

  function invalidate(): void {
    const id = toValue(roomId)
    if (id) {
      void queryClient.invalidateQueries({ queryKey: roomKeys.invites(id) })
    }
  }

  const createMutation = useMutation<InviteDTO, Error, { inviteeId: string }>({
    mutationFn: ({ inviteeId }) => createInvite(toValue(roomId) as string, inviteeId.trim()),
    onSuccess: invalidate,
  })

  const revokeMutation = useMutation<InviteDTO, Error, { inviteId: string }>({
    mutationFn: ({ inviteId }) => revokeInvite(inviteId),
    onSettled: invalidate,
  })

  return {
    ...query,
    invites,
    invalidate,
    createMutation,
    revokeMutation,
  }
}
