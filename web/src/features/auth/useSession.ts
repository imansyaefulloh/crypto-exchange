import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, request } from '../../lib/api'

export interface User {
  id: string
  email: string
  verified: boolean
  admin: boolean
}

/** The logged-in user, or null. The cookie itself is invisible to JavaScript. */
export function useSession() {
  return useQuery({
    queryKey: ['session'],
    queryFn: async ({ signal }) => {
      try {
        return await request<User>('/me', { signal })
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) return null
        throw error
      }
    },
    staleTime: 60_000,
  })
}

export function useLogin() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: { email: string; password: string }) => request('/auth/login', { method: 'POST', body }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['session'] }),
  })
}

export function useLogout() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => request('/auth/logout', { method: 'POST' }),
    onSuccess: () => {
      // Forget everything, so the next person at this computer sees nothing.
      queryClient.setQueryData(['session'], null)
      queryClient.removeQueries({ predicate: (query) => query.queryKey[0] !== 'session' })
    },
  })
}
