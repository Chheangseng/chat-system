import type { MaybeRefOrGetter } from 'vue'
import type { CursorData } from '@/types/api'
import type { PublicUserDTO } from '@/types/chat'
import { useInfiniteQuery, useQuery } from '@tanstack/vue-query'
import { computed, ref, toValue, watch } from 'vue'
import { fetchUsers } from '@/api/users'

export const userKeys = {
  all: ['users'] as const,
  directory: ['users', 'directory'] as const,
  search: (q: string) => ['users', 'search', q] as const,
}

const knownUsers = ref<Record<string, PublicUserDTO>>({})

function rememberUsers(items: PublicUserDTO[]): void {
  if (items.length === 0) {
    return
  }
  const next = { ...knownUsers.value }
  for (const u of items) {
    next[u.id] = u
  }
  knownUsers.value = next
}

export function clearKnownUsers(): void {
  knownUsers.value = {}
}

export function useUserDirectory(enabled: MaybeRefOrGetter<boolean> = true) {
  const query = useQuery<CursorData<PublicUserDTO>, Error>({
    queryKey: userKeys.directory,
    queryFn: async ({ signal }) => {
      const res = await fetchUsers({ limit: 100, signal })
      rememberUsers(res.items)
      return res
    },
    enabled: computed(() => Boolean(toValue(enabled))),
    staleTime: 60_000,
  })

  return {
    usersById: knownUsers,
    directoryQuery: query,
  }
}

export function useUserSearch(
  queryText: MaybeRefOrGetter<string>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const debouncedQuery = ref(toValue(queryText).trim())
  let timer: ReturnType<typeof setTimeout> | null = null

  watch(
    () => toValue(queryText),
    (val) => {
      if (timer) {
        clearTimeout(timer)
      }
      timer = setTimeout(() => {
        debouncedQuery.value = val.trim()
      }, 200)
    },
  )

  const query = useInfiniteQuery<CursorData<PublicUserDTO>, Error>({
    queryKey: computed(() => userKeys.search(debouncedQuery.value)),
    queryFn: async ({ pageParam, signal }) => {
      const res = await fetchUsers({
        q: debouncedQuery.value || undefined,
        before: typeof pageParam === 'string' ? pageParam : undefined,
        limit: 20,
        signal,
      })
      rememberUsers(res.items)
      return res
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (lastPage) => (lastPage.hasMore ? lastPage.nextCursor : undefined),
    enabled: computed(() => Boolean(toValue(enabled))),
    staleTime: 30_000,
  })

  const users = computed<PublicUserDTO[]>(() => {
    const pages = query.data.value?.pages ?? []
    const seen = new Set<string>()
    const result: PublicUserDTO[] = []
    for (const page of pages) {
      for (const item of page.items) {
        if (!seen.has(item.id)) {
          seen.add(item.id)
          result.push(item)
        }
      }
    }
    return result
  })

  return {
    users,
    usersById: knownUsers,
    isPending: query.isPending,
    isError: query.isError,
    error: query.error,
    hasNextPage: query.hasNextPage,
    isFetchingNextPage: query.isFetchingNextPage,
    fetchNextPage: query.fetchNextPage,
    refetch: query.refetch,
  }
}
