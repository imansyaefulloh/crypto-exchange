import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { request } from '../../lib/api'
import type { Page } from '../wallet/api'

export interface Market {
  symbol: string
  price_decimals: number
  quantity_decimals: number
  max_quantity: string
  max_leverage: number
  default_leverage: number
  maker_fee: string
  taker_fee: string
  index_price: string
  mark_price: string
}

export type Side = 'buy' | 'sell'

export interface Order {
  id: string
  symbol: string
  side: Side
  type: 'limit' | 'market'
  price: string
  quantity: string
  filled: string
  status: 'pending' | 'open' | 'partially_filled' | 'filled' | 'cancelled' | 'rejected'
  reason: string
  created_at: string
}

export interface Book {
  bids: [price: string, quantity: string][]
  asks: [price: string, quantity: string][]
}

// WebSocket will replace this polling.
const REFRESH_MS = 1000

export function useMarkets() {
  return useQuery({
    queryKey: ['markets'],
    queryFn: ({ signal }) => request<Market[]>('/markets', { signal }),
    refetchInterval: REFRESH_MS,
  })
}

export function useBook(symbol: string) {
  return useQuery({
    queryKey: ['book', symbol],
    queryFn: ({ signal }) => request<Book>(`/markets/${symbol}/book`, { signal }),
    refetchInterval: REFRESH_MS,
  })
}

export function useOpenOrders(symbol: string) {
  return useQuery({
    queryKey: ['orders', 'open', symbol],
    queryFn: ({ signal }) => request<Page<Order>>(`/orders?state=open&symbol=${symbol}`, { signal }),
    refetchInterval: REFRESH_MS,
  })
}

/** The newest orders in any state, to find out what became of a new one. */
export function useRecentOrders(symbol: string, enabled: boolean) {
  return useQuery({
    queryKey: ['orders', 'recent', symbol],
    queryFn: ({ signal }) => request<Page<Order>>(`/orders?symbol=${symbol}`, { signal }),
    refetchInterval: 500,
    enabled,
  })
}

export interface NewOrder {
  symbol: string
  side: Side
  type: 'limit'
  price: string
  quantity: string
}

export function usePlaceOrder() {
  return useMutation({
    mutationFn: ({ order, key }: { order: NewOrder; key: string }) =>
      request<{ id: string }>('/orders', { method: 'POST', body: order, headers: { 'Idempotency-Key': key } }),
  })
}

export function useCancelOrder() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => request(`/orders/${id}`, { method: 'DELETE' }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['orders'] }),
  })
}

export function useCancelAll(symbol: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => request(`/orders?symbol=${symbol}`, { method: 'DELETE' }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['orders'] }),
  })
}
