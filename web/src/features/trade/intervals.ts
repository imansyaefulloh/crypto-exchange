import { sumDecimals } from '../../lib/decimal'
import type { Candle } from './candles'

/** The server has candles of these lengths, and sends live updates for them. */
export const INTERVALS = ['1m', '3m', '5m', '15m', '30m', '1h', '2h', '4h', '6h', '8h', '12h', '1d', '1w']

/** One of INTERVALS, or a custom one such as 7m, 5h, 3d, 2w, or 1M for a month. */
export type Interval = string

export const UNITS = {
  m: { name: 'Minutes', max: 59, minutes: 1 },
  h: { name: 'Hours', max: 23, minutes: 60 },
  d: { name: 'Days', max: 365, minutes: 1440 },
  w: { name: 'Weeks', max: 52, minutes: 7 * 1440 },
  M: { name: 'Months', max: 12, minutes: 30.44 * 1440 }, // on average
}
export type Unit = keyof typeof UNITS

function split(interval: Interval): [count: number, unit: Unit] {
  return [parseInt(interval), interval.slice(-1) as Unit]
}

export function isInterval(text: string): boolean {
  if (!/^[1-9]\d{0,2}[mhdwM]$/.test(text)) return false
  const [count, unit] = split(text)
  return count <= UNITS[unit].max
}

/** How long it is, for sorting and comparing. 7d and 1w are the same. */
export function minutesOf(interval: Interval): number {
  const [count, unit] = split(interval)
  return count * UNITS[unit].minutes
}

/** As traders write it: 5m, but 4H and 1D. 1M is a month. */
export const title = (interval: Interval) => (interval.endsWith('m') ? interval : interval.toUpperCase())

/** The interval whose candles can be joined to this one. A saved interval is its own base. */
export function baseOf(interval: Interval): Interval {
  if (INTERVALS.includes(interval)) return interval
  const unit = split(interval)[1]
  if (unit === 'w') return '1w'
  if (unit === 'd' || unit === 'M') return '1d'
  return INTERVALS.findLast((i) => minutesOf(i) < minutesOf(interval) && minutesOf(interval) % minutesOf(i) === 0) ?? '1m'
}

const MINUTE = 60_000
const DAY = 1440 * MINUTE
/** Longer candles count from January 1 of the year 1, a Monday, as in Go. */
const YEAR_1 = -719_162 * DAY

/** When the candle with this moment begins. The server does the same in custom.go. */
export function startOf(interval: Interval, time: string): string {
  const at = Date.parse(time)
  const [count, unit] = split(interval)
  const length = minutesOf(interval) * MINUTE
  let start: number
  if (unit === 'M') {
    const date = new Date(at)
    const months = date.getUTCFullYear() * 12 + date.getUTCMonth()
    start = Date.UTC(Math.floor(months / 12), (months % 12) - (months % count))
  } else {
    // Below a day, the candles begin again at every midnight UTC.
    const origin = unit === 'm' || unit === 'h' ? Math.floor(at / DAY) * DAY : YEAR_1
    start = at - ((at - origin) % length)
  }
  return new Date(start).toISOString().replace('.000', '')
}

/** When the candle with this moment ends, in milliseconds. */
export function endOf(interval: Interval, now: number): number {
  const start = new Date(startOf(interval, new Date(now).toISOString()))
  const [count, unit] = split(interval)
  if (unit === 'M') return Date.UTC(start.getUTCFullYear(), start.getUTCMonth() + count)
  const end = start.getTime() + minutesOf(interval) * MINUTE
  // Below a day, the last candle before midnight can be shorter.
  return unit === 'm' || unit === 'h' ? Math.min(end, (Math.floor(now / DAY) + 1) * DAY) : end
}

/** Joins shorter candles, oldest first, to those of a longer interval. */
export function joinCandles(shorter: Candle[], interval: Interval): Candle[] {
  const groups = new Map<string, Candle[]>()
  for (const c of shorter) {
    const start = startOf(interval, c.time)
    const group = groups.get(start)
    if (group) group.push(c)
    else groups.set(start, [c])
  }
  return [...groups].map(([time, all]) => ({
    time,
    open: all[0]?.open ?? '',
    high: all.reduce((best, c) => (Number(c.high) > Number(best) ? c.high : best), all[0]?.high ?? ''),
    low: all.reduce((best, c) => (Number(c.low) < Number(best) ? c.low : best), all[0]?.low ?? ''),
    close: all.at(-1)?.close ?? '',
    volume: sumDecimals(all.map((c) => c.volume)),
    buy_volume: all.every((c) => c.buy_volume !== undefined) ? sumDecimals(all.map((c) => c.buy_volume ?? '0')) : undefined,
  }))
}
