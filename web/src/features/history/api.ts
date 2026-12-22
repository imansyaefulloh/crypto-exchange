import { useInfiniteQuery } from '@tanstack/react-query'
import { request } from '../../lib/api'
import type { Order, Side } from '../trade/api'
import type { Page } from '../wallet/api'

export interface Fill {
  id: string
  order_id: string
  symbol: string
  side: Side
  price: string
  quantity: string
  fee: string
  realized_pnl: string
  role: 'maker' | 'taker'
  created_at: string
}

export interface Liquidation {
  id: string
  symbol: string
  side: 'long' | 'short'
  quantity: string
  entry_price: string
  margin: string
  mark_price: string
  closed: string
  close_price: string | null
  realized_pnl: string
  /** What the insurance fund had to pay. */
  insured: string
  fee: string
  returned: string
  finished: boolean
  created_at: string
}

export interface Trigger {
  id: string
  symbol: string
  kind: 'take_profit' | 'stop_loss'
  price: string
  status: 'active' | 'triggered' | 'cancelled'
  reason: string
  created_at: string
  updated_at: string
}

export interface FundingPayment {
  id: string
  symbol: string
  side: 'long' | 'short'
  quantity: string
  /** Negative when the user paid. */
  amount: string
  rate: string
  mark_price: string
  created_at: string
}

function usePages<T>(name: string) {
  return useInfiniteQuery({
    queryKey: ['history', name],
    queryFn: ({ pageParam, signal }) =>
      request<Page<T>>(pageParam ? `/${name}?before=${pageParam}` : `/${name}`, { signal }),
    initialPageParam: '',
    getNextPageParam: (page) => page.next,
  })
}

export const useOrderHistory = () => usePages<Order>('orders')
export const useLiquidationHistory = () => usePages<Liquidation>('liquidations')
export const useTriggerHistory = () => usePages<Trigger>('triggers')
export const useFundingHistory = () => usePages<FundingPayment>('funding')
export const useFillHistory = () => usePages<Fill>('fills')
