import type { LoginPayload, RegisterPayload } from '@/api/auth'
import type { AuthResponse, UpdateMeRequest, UserDTO } from '@/types/chat'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { fetchMe, login, register, updateMe } from '@/api/auth'
import { getAuthToken, persistAuthToken } from '@/api/client'

export const authKeys = {
  me: ['auth', 'me'] as const,
}

const tokenRef = ref<string | null>(getAuthToken())

export function useAuth() {
  const queryClient = useQueryClient()

  const meQuery = useQuery<UserDTO, Error>({
    queryKey: authKeys.me,
    queryFn: ({ signal }) => fetchMe(signal),
    enabled: computed(() => Boolean(tokenRef.value)),
    retry: false,
    staleTime: 5 * 60_000,
  })

  function handleAuthSuccess(res: AuthResponse): void {
    persistAuthToken(res.access_token)
    tokenRef.value = res.access_token
    queryClient.setQueryData(authKeys.me, res.user)
  }

  const loginMutation = useMutation<AuthResponse, Error, LoginPayload>({
    mutationFn: login,
    onSuccess: handleAuthSuccess,
  })

  const registerMutation = useMutation<AuthResponse, Error, RegisterPayload>({
    mutationFn: register,
    onSuccess: handleAuthSuccess,
  })

  const updateMeMutation = useMutation<UserDTO, Error, UpdateMeRequest>({
    mutationFn: updateMe,
    onSuccess: (updatedUser) => {
      queryClient.setQueryData(authKeys.me, updatedUser)
    },
  })

  function logout(): void {
    persistAuthToken(null)
    tokenRef.value = null
    queryClient.clear()
  }

  const user = computed<UserDTO | null>(() => meQuery.data.value ?? null)
  const isAuthenticated = computed(() => Boolean(tokenRef.value && user.value))
  const isRestoringSession = computed(
    () => Boolean(tokenRef.value) && meQuery.isPending.value,
  )

  return {
    token: tokenRef,
    user,
    isAuthenticated,
    isRestoringSession,
    meError: meQuery.error,
    loginMutation,
    registerMutation,
    updateMeMutation,
    logout,
  }
}
