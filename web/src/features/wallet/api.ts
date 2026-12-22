import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { request } from '../../lib/api'

export interface Balance {
  available: string
  in_orders: string
}

export interface LedgerEntry {
  id: string
  reason: string
  amount: string
  created_at: string
}

export interface Page<T> {
  items: T[]
  next: string | null
}

// Asks again every two seconds, because the engine works in the background.
const REFRESH_MS = 2000

export function useBalance() {
  return useQuery({
    queryKey: ['account'],
    queryFn: ({ signal }) => request<Balance>('/account', { signal }),
    refetchInterval: REFRESH_MS,
  })
}

export function useLedger() {
  return useInfiniteQuery({
    queryKey: ['ledger'],
    queryFn: ({ pageParam, signal }) =>
      request<Page<LedgerEntry>>(pageParam ? `/ledger?before=${pageParam}` : '/ledger', { signal }),
    initialPageParam: '',
    getNextPageParam: (page) => page.next,
    refetchInterval: REFRESH_MS,
  })
}

export function useDeposit() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ amount, key }: { amount: string; key: string }) =>
      request<{ id: string; amount: string }>('/deposits', {
        method: 'POST',
        body: { amount },
        headers: { 'Idempotency-Key': key },
      }),
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: ['account'] }),
        queryClient.invalidateQueries({ queryKey: ['ledger'] }),
      ]),
  })
}
