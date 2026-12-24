import { skipToken, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo } from 'react'
import { sumDecimals } from '../../lib/decimal'
import { request } from '../../lib/api'
import { useChannel } from '../../lib/liveContext'
import { baseOf, joinCandles, type Interval } from './intervals'

export interface Candle {
  /** When the candle starts, in UTC. */
  time: string
  open: string
  high: string
  low: string
  close: string
  volume: string
  /** The part of the volume where the taker was the buyer. */
  buy_volume?: string
}

const MAX_LIVE = 1000

/**
 * Joins the history with live candles, oldest first. The volume of a candle
 * only grows, so the version with more volume is the newer one.
 */
export function mergeCandles(history: Candle[], live: Candle[]): Candle[] {
  const byTime = new Map(history.map((c) => [c.time, c]))
  for (const c of live) {
    const known = byTime.get(c.time)
    if (!known || Number(c.volume) > Number(known.volume)) byTime.set(c.time, c)
  }
  return [...byTime.values()].sort((a, b) => (a.time < b.time ? -1 : 1))
}

const DAY_MS = 24 * 3600_000

/** The 24 hours until the newest candle. Before a full day, it's everything so far. */
export function lastDay(candles: Candle[]): Candle[] {
  const newest = candles.at(-1)
  if (!newest) return []
  return candles.filter((c) => Date.parse(c.time) > Date.parse(newest.time) - DAY_MS)
}

export function summarizeDay(candles: Candle[]) {
  const day = lastDay(candles)
  const [first] = day
  if (!first) return null
  const extreme = (pick: (c: Candle) => string, better: (a: number, b: number) => boolean) =>
    day.map(pick).reduce((best, next) => (better(Number(next), Number(best)) ? next : best))
  return {
    open: first.open,
    high: extreme((c) => c.high, (a, b) => a > b),
    low: extreme((c) => c.low, (a, b) => a < b),
    volume: sumDecimals(day.map((c) => c.volume)),
  }
}

export type DaySummary = ReturnType<typeof summarizeDay>

/** How far the price moved since the day began. Null when there is no price yet. */
export function changeOfDay(last: string | null, day: DaySummary) {
  if (!last || !day) return null
  const amount = sumDecimals([last, `-${day.open}`])
  const direction = Math.sign(Number(amount))
  const plus = direction > 0 ? '+' : ''
  return {
    amount,
    plus,
    percent: `${plus}${((100 * Number(amount)) / Number(day.open)).toFixed(2)}%`,
    color: direction > 0 ? 'text-buy' : direction < 0 ? 'text-sell' : '',
  }
}

export function useDay(symbol: string): DaySummary {
  const { candles } = useCandles(symbol, '15m')
  return useMemo(() => summarizeDay(candles), [candles])
}

/** The newest candle of a custom interval is joined from live shorter ones. */
export function useCandles(symbol: string, interval: Interval) {
  const base = baseOf(interval)
  const shorter = useSavedCandles(symbol, base)
  // Without a custom interval, this is the same request, and it's sent only once.
  const history = useQuery(historyOf(symbol, interval))
  const candles = useMemo(() => {
    if (base === interval) return shorter.candles
    if (!history.data) return []
    // The oldest joined candle may lack its beginning. If the history doesn't have it, leave it out.
    const oldest = history.data[0]?.time ?? ''
    return mergeCandles(history.data, joinCandles(shorter.candles, interval).filter((c) => c.time >= oldest))
  }, [base, interval, shorter.candles, history.data])
  return { candles, isSuccess: history.isSuccess, error: history.error }
}

const historyOf = (symbol: string, interval: Interval) => ({
  queryKey: ['candles', symbol, interval],
  queryFn: ({ signal }: { signal: AbortSignal }) => request<Candle[]>(`/markets/${symbol}/candles?interval=${interval}`, { signal }),
})

function useSavedCandles(symbol: string, interval: Interval) {
  const queryClient = useQueryClient()
  const { queryKey: historyKey } = historyOf(symbol, interval)
  const liveKey = ['candles', 'live', symbol, interval]
  const history = useQuery(historyOf(symbol, interval))
  const live = useQuery<Candle[]>({ queryKey: liveKey, queryFn: skipToken }).data

  useChannel(`candles:${symbol}:${interval}`, (data) => {
    const candle = data as Candle
    const known = queryClient.getQueryData<Candle[]>(liveKey)
    // If a new candle began before our first message, we missed the end of the
    // one before it.
    const newest = queryClient.getQueryData<Candle[]>(historyKey)?.at(-1)
    if (!known && newest && newest.time < candle.time) void queryClient.invalidateQueries({ queryKey: historyKey })
    queryClient.setQueryData<Candle[]>(liveKey, (old = []) => [...old.filter((c) => c.time !== candle.time), candle].slice(-MAX_LIVE))
  })

  const candles = useMemo(() => mergeCandles(history.data ?? [], live ?? []), [history.data, live])
  return { candles }
}
