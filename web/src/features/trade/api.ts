import { useState } from 'react'
import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { request } from '../../lib/api'
import type { Page } from '../wallet/api'

export interface Market {
  symbol: string
  price_decimals: number
  quantity_decimals: number
  max_quantity: string
  max_leverage: number
  default_leverage: number
  maintenance_rate: string
  maker_fee: string
  taker_fee: string
  index_price: string
  mark_price: string
  last_price: string | null
  /** The estimate for the next settlement. Longs pay when it is positive. */
  funding_rate: string
  next_funding_at: string | null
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
  take_profit: string | null
  stop_loss: string | null
  /** Higher for a newer state of the same order. */
  version: number
  created_at: string
}

/** The newest state of each order that we heard about, by id. */
export type LiveOrders = Record<string, Order>

export interface Trade {
  id: string
  price: string
  quantity: string
  side: Side
  time: string
}

export interface Book {
  bids: [price: string, quantity: string][]
  asks: [price: string, quantity: string][]
}

export function useMarkets() {
  return useQuery({
    queryKey: ['markets'],
    queryFn: ({ signal }) => request<Market[]>('/markets', { signal }),
  })
}

export function useBook(symbol: string) {
  return useQuery({
    queryKey: ['book', symbol],
    queryFn: ({ signal }) => request<Book>(`/markets/${symbol}/book`, { signal }),
  })
}

export const MAX_TRADES = 50

/** The newest trades, newest first. */
export function useTrades(symbol: string): Trade[] {
  const saved = useQuery({
    queryKey: ['trades', symbol],
    queryFn: ({ signal }) => request<Trade[]>(`/markets/${symbol}/trades`, { signal }),
  }).data
  const live = useQuery<Trade[]>({ queryKey: ['trades', 'live', symbol], queryFn: skipToken }).data
  const byId = new Map([...(saved ?? []), ...(live ?? [])].map((t) => [t.id, t]))
  return [...byId.values()].sort((a, b) => Number(b.id) - Number(a.id)).slice(0, MAX_TRADES)
}

const useLiveOrders = () => useQuery<LiveOrders>({ queryKey: ['orders', 'live'], queryFn: skipToken }).data

/**
 * Open orders, newest first. The API reads them from the database, which is a
 * little behind the live messages, so the newer state of each order wins.
 */
export function useOpenOrders(symbol: string) {
  const query = useQuery({
    queryKey: ['orders', 'open', symbol],
    queryFn: ({ signal }) => request<Page<Order>>(`/orders?state=open&symbol=${symbol}`, { signal }),
    refetchInterval: 15_000, // in case a message got lost
  })
  const newest = new Map(query.data?.items.map((o) => [o.id, o]))
  for (const o of Object.values(useLiveOrders() ?? {})) {
    if (o.symbol === symbol && o.version >= (newest.get(o.id)?.version ?? 0)) newest.set(o.id, o)
  }
  const orders = [...newest.values()]
    .filter((o) => o.status === 'open' || o.status === 'partially_filled')
    .sort((a, b) => (a.id < b.id ? 1 : -1))
  return { orders, isSuccess: query.isSuccess, error: query.error }
}

/** Finds out what the engine decided about a new order. */
export function usePlacedOrder(placed: PlacedOrder | null) {
  const live = useLiveOrders()?.[placed?.id ?? '']
  // Asking the API is only a reserve for when live messages don't arrive.
  const query = useQuery({
    queryKey: ['orders', 'recent', placed?.symbol, placed?.id],
    queryFn: ({ signal }) => request<Page<Order>>(`/orders?symbol=${placed?.symbol ?? ''}`, { signal }),
    refetchInterval: ({ state }) => (state.data?.items.some((o) => o.id === placed?.id) ? false : 1000),
    enabled: placed !== null && !live,
  })
  return live ?? query.data?.items.find((o) => o.id === placed?.id)
}

export interface NewOrder {
  symbol: string
  side: Side
  type: 'limit' | 'market'
  price?: string
  quantity: string
  reduce_only: boolean
  take_profit?: string
  stop_loss?: string
}

export type PlacedOrder = NewOrder & { id: string }

/** The key makes sure that the same order is never placed twice. */
export const sendOrder = (order: NewOrder, key: string) =>
  request<{ id: string }>('/orders', { method: 'POST', body: order, headers: { 'Idempotency-Key': key } })

/**
 * Places orders. Sending the same order again after an error uses the same key,
 * so it can't be placed twice.
 */
export function usePlaceOrder(onPlaced: (order: PlacedOrder) => void) {
  const [attempt, setAttempt] = useState({ order: '', key: '' })
  const mutation = useMutation({
    mutationFn: ({ order, key }: { order: NewOrder; key: string }) => sendOrder(order, key),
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

/** Replaces both triggers of a position. null removes them. */
export function useSetTriggers(symbol: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (triggers: { take_profit: string; stop_loss: string } | null) =>
      triggers
        ? request(`/positions/${symbol}/triggers`, { method: 'PUT', body: triggers })
        : request(`/positions/${symbol}/triggers`, { method: 'DELETE' }),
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
