import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { request } from '../../lib/api'

/** The names that the server uses. NAMES has the ones for people. */
export type Scenario = 'crash' | 'pump' | 'calm'

export const NAMES: Record<Scenario, string> = {
  pump: 'Pump',
  crash: 'Dump',
  calm: 'Sideways',
}

export interface Running {
  scenario: Scenario
  elapsed_seconds: number
  total_seconds: number
}

/** What is running now, for users who are logged in. */
export function useRunning(enabled: boolean) {
  return useQuery({
    queryKey: ['scenarios'],
    queryFn: ({ signal }) => request<{ running: Running | null }>('/scenarios', { signal }),
    enabled,
    // Somebody else may start one at any time. While one runs, we count its seconds.
    refetchInterval: (query) => (query.state.data?.running ? 1000 : 5000),
  })
}

export function useStartScenario() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (scenario: Scenario) => request('/scenarios', { method: 'POST', body: { scenario } }),
    onSettled: () =>
      Promise.all(['scenarios', 'admin-status'].map((key) => queryClient.invalidateQueries({ queryKey: [key] }))),
  })
}
