import { useQuery } from '@tanstack/react-query'
import { request } from '../../lib/api'
import type { Running, Scenario } from '../scenarios/api'

interface Status {
  running: Running | null
  bot_requests: { maker: number; noise: number }
  actions: {
    id: number
    user_id: string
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
