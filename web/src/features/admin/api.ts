import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { request } from '../../lib/api'

export type Scenario = 'crash' | 'pump' | 'calm'

interface Status {
  running: {
    scenario: Scenario
    elapsed_seconds: number
    total_seconds: number
  } | null
  bot_requests: { maker: number; noise: number }
  actions: {
    id: number
    admin_id: string
    action: Scenario
    created_at: string
  }[]
}

export function useStatus() {
  return useQuery({
    queryKey: ['admin-status'],
    queryFn: ({ signal }) => request<Status>('/admin/status', { signal }),
    refetchInterval: 1000,
  })
}

export function useStartScenario() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (scenario: Scenario) => request('/admin/scenarios', { method: 'POST', body: { scenario } }),
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['admin-status'] }),
  })
}
