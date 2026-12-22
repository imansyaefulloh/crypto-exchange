import { useQueryClient, type QueryClient, type QueryKey } from '@tanstack/react-query'
import { use, useEffect, useRef, useState } from 'react'
import { LiveContext, useChannel, useIsLive } from '../../lib/liveContext'
import type { Liquidation } from '../history/api'
import type { Balance } from '../wallet/api'
import { MAX_TRADES, type Book, type LiveOrders, type Market, type Order, type Trade } from './api'

// Live messages go into the same cache that holds the answers of the API. The
// components don't need to know where their data came from.

const MAX_ORDERS = 500

/** Replaces cached data. An answer that is still on its way would be older. */
async function replace(queryClient: QueryClient, queryKey: QueryKey, data: unknown) {
  await queryClient.cancelQueries({ queryKey, exact: true })
  queryClient.setQueryData(queryKey, data)
}

export function useLiveMarket(symbol: string) {
  const queryClient = useQueryClient()
  useChannel(`book:${symbol}`, (data) => {
    void replace(queryClient, ['book', symbol], data as Book)
  })
  useChannel(`ticker:${symbol}`, (data) => {
    const ticker = data as Pick<Market, 'index_price' | 'mark_price' | 'last_price' | 'funding_rate' | 'next_funding_at'>
    queryClient.setQueryData<Market[]>(['markets'], (all) => all?.map((m) => (m.symbol === symbol ? { ...m, ...ticker } : m)))
  })
  useChannel(`trades:${symbol}`, (data) => {
    const trade = data as Trade
    queryClient.setQueryData<Trade[]>(['trades', 'live', symbol], (old = []) =>
      old.some((t) => t.id === trade.id) ? old : [trade, ...old].slice(0, MAX_TRADES),
    )
  })
}

type AccountNews = { type: 'account'; account: Balance } | { type: 'order'; order: Order } | { type: 'fill' | 'trigger' | 'funding' } | { type: 'liquidation'; liquidation: Liquidation }

/** Keeps the balances, positions, and orders of the logged-in user fresh. */
export function LiveAccount() {
  const queryClient = useQueryClient()
  const live = use(LiveContext)
  const reloadHistory = useReloadHistory()
  useChannel('account', (data) => {
    const news = data as AccountNews
    if (news.type === 'account') void replace(queryClient, ['account'], news.account)
    if (news.type === 'order') {
      queryClient.setQueryData<LiveOrders>(['orders', 'live'], (old = {}) => addOrder(old, news.order))
    }
    if (news.type === 'liquidation') queryClient.setQueryData(['liquidation', 'latest'], news.liquidation)
    if (news.type !== 'account' && news.type !== 'order') reloadHistory()
  })
  // We may have missed the end of an order, so what we know no longer counts.
  useEffect(
    () =>
      live.onReconnect(() => {
        queryClient.setQueryData<LiveOrders>(['orders', 'live'], {})
      }),
    [live, queryClient],
  )
  return null
}

/**
 * Reloads the history a moment after the last message. Messages come directly
 * from the engine, but the history from the database, where the worker first has
 * to save it.
 */
function useReloadHistory() {
  const queryClient = useQueryClient()
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(
    () => () => {
      clearTimeout(timer.current)
    },
    [],
  )
  return () => {
    clearTimeout(timer.current)
    timer.current = setTimeout(() => void queryClient.invalidateQueries({ queryKey: ['history'] }), 1000)
  }
}

function addOrder(old: LiveOrders, order: Order): LiveOrders {
  const known = old[order.id]
  if (known && known.version > order.version) return old
  // Every message carries its own time. The first one is when the order began.
  const added = { ...old, [order.id]: { ...order, created_at: known?.created_at ?? order.created_at } }
  const ids = Object.keys(added)
  if (ids.length <= MAX_ORDERS) return added
  // Ids increase over time, so this forgets the oldest.
  return Object.fromEntries(ids.sort().slice(-MAX_ORDERS).map((id) => [id, added[id]])) as LiveOrders
}

/** True when live updates have been missing for a moment, not just a blink. */
export function useIsStale(): boolean {
  const live = useIsLive()
  const [stale, setStale] = useState(false)
  useEffect(() => {
    if (live) return
    const timer = setTimeout(() => {
      setStale(true)
    }, 1500)
    return () => {
      clearTimeout(timer)
      setStale(false)
    }
  }, [live])
  return stale && !live
}
