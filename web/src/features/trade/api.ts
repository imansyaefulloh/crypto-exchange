import { useState } from 'react'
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
  reduce_only: boolean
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

/** Finds out what the engine decided about a new order. */
export function usePlacedOrder(placed: PlacedOrder | null) {
  const query = useQuery({
    queryKey: ['orders', 'recent', placed?.symbol, placed?.id],
    queryFn: ({ signal }) => request<Page<Order>>(`/orders?symbol=${placed?.symbol ?? ''}`, { signal }),
    refetchInterval: ({ state }) => (state.data?.items.some((o) => o.id === placed?.id) ? false : 500),
    enabled: placed !== null,
  })
  return query.data?.items.find((o) => o.id === placed?.id)
}

export interface NewOrder {
  symbol: string
  side: Side
  type: 'limit' | 'market'
  price?: string
  quantity: string
  reduce_only: boolean
}

export type PlacedOrder = NewOrder & { id: string }

/**
 * Places orders. Sending the same order again after an error uses the same key,
 * so it can't be placed twice.
 */
export function usePlaceOrder(onPlaced: (order: PlacedOrder) => void) {
  const [attempt, setAttempt] = useState({ order: '', key: '' })
  const mutation = useMutation({
    mutationFn: ({ order, key }: { order: NewOrder; key: string }) =>
      request<{ id: string }>('/orders', { method: 'POST', body: order, headers: { 'Idempotency-Key': key } }),
    onSuccess: ({ id }, { order }) => {
      setAttempt({ order: '', key: '' })
      onPlaced({ ...order, id })
    },
  })
  return {
    isPending: mutation.isPending,
    error: mutation.error,
    place(order: NewOrder) {
      const text = JSON.stringify(order)
      const key = attempt.order === text ? attempt.key : crypto.randomUUID()
      setAttempt({ order: text, key })
      mutation.mutate({ order, key })
    },
  }
}

export function useSetLeverage(symbol: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (leverage: number) => request(`/markets/${symbol}/leverage`, { method: 'PUT', body: { leverage } }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['account'] }),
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
