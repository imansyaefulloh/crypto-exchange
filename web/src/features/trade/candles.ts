import { skipToken, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo } from 'react'
import { sumDecimals } from '../../lib/decimal'
import { request } from '../../lib/api'
import { useChannel } from '../../lib/liveContext'

export const INTERVALS = ['1m', '5m', '15m', '1h', '4h', '1d'] as const
export type Interval = (typeof INTERVALS)[number]

export interface Candle {
  /** When the candle starts, in UTC. */
  time: string
  open: string
  high: string
  low: string
  close: string
  volume: string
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
export function summarizeDay(candles: Candle[]) {
  const newest = candles.at(-1)
  if (!newest) return null
  const day = candles.filter((c) => Date.parse(c.time) > Date.parse(newest.time) - DAY_MS)
  const extreme = (pick: (c: Candle) => string, better: (a: number, b: number) => boolean) =>
    day.map(pick).reduce((best, next) => (better(Number(next), Number(best)) ? next : best))
  return {
    open: (day[0] ?? newest).open,
    high: extreme((c) => c.high, (a, b) => a > b),
    low: extreme((c) => c.low, (a, b) => a < b),
    volume: sumDecimals(day.map((c) => c.volume)),
  }
}

export type DaySummary = ReturnType<typeof summarizeDay>

export function useDay(symbol: string): DaySummary {
  const { candles } = useCandles(symbol, '15m')
  return useMemo(() => summarizeDay(candles), [candles])
}

export function useCandles(symbol: string, interval: Interval) {
  const queryClient = useQueryClient()
  const historyKey = ['candles', symbol, interval]
  const liveKey = ['candles', 'live', symbol, interval]
  const history = useQuery({
    queryKey: historyKey,
    queryFn: ({ signal }) => request<Candle[]>(`/markets/${symbol}/candles?interval=${interval}`, { signal }),
  })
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
  return { candles, isSuccess: history.isSuccess, error: history.error }
}
