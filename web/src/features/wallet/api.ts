import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { request } from '../../lib/api'
import { sumDecimals } from '../../lib/decimal'

export type PositionSide = 'long' | 'short'

export interface Position {
  symbol: string
  side: PositionSide
  quantity: string
  entry_price: string
  mark_price: string
  margin: string
  unrealized_pnl: string
  liquidation_price: string | null
  leverage: number
  take_profit: string | null
  stop_loss: string | null
  /** The exchange is closing it now, after a trigger or a liquidation. */
  closing: boolean
}

export interface Balance {
  available: string
  in_orders: string
  in_positions: string
  positions: Position[]
  /** By market, only where the user has used it. */
  leverage: Record<string, number>
}

/** The profit of all open positions, and everything the user has together with it. */
export function addUp(balance: Balance) {
  const profit = sumDecimals(balance.positions.map((p) => p.unrealized_pnl))
  return { profit, total: sumDecimals([balance.available, balance.in_orders, balance.in_positions, profit]) }
}

export interface LedgerEntry {
  id: string
  reason: string
  amount: string
  created_at: string
}

export interface Deposit {
  id: string
  amount: string
  status: 'pending' | 'completed' | 'rejected'
  created_at: string
}

export interface Page<T> {
  items: T[]
  next: string | null
}

// The ledger has no live updates, because it is saved a moment later.
const REFRESH_MS = 2000

export function useBalance() {
  return useQuery({
    queryKey: ['account'],
    queryFn: ({ signal }) => request<Balance>('/account', { signal }),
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

/**
 * How much the user has deposited today, which starts at midnight UTC. It is
 * null when one page doesn't reach back that far, because a sum that is too
 * small would promise too much.
 */
export function useDepositedToday() {
  return useQuery({
    queryKey: ['deposits'],
    queryFn: ({ signal }) => request<Page<Deposit>>('/deposits', { signal }),
    select: ({ items, next }) => {
      const day = new Date().toISOString().slice(0, 10)
      const today = items.filter((d) => new Date(d.created_at).toISOString().startsWith(day))
      if (next && today.length === items.length) return null
      return sumDecimals(today.filter((d) => d.status !== 'rejected').map((d) => d.amount))
    },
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
        queryClient.invalidateQueries({ queryKey: ['deposits'] }),
      ]),
  })
}
