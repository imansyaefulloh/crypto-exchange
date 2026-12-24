import type { PriceBar } from '../priceBars'

/** One value for each bar. Null while there aren't enough bars yet. */
export type Values = (number | null)[]

/** The average of the last values. */
export function sma(values: Values, length: number): Values {
  return values.map((_, i) => {
    const last = values.slice(Math.max(0, i + 1 - length), i + 1)
    if (last.length < length || last.includes(null)) return null
    return last.reduce<number>((sum, v) => sum + (v ?? 0), 0) / length
  })
}

/** An average where the newest value has this weight. It starts with a simple average. */
function weighted(values: Values, length: number, weight: number): Values {
  const start = sma(values, length)
  let before: number | null = null
  return values.map((v, i) => {
    before = before === null || v === null ? (start[i] ?? null) : before + weight * (v - before)
    return before
  })
}

export const ema = (values: Values, length: number) => weighted(values, length, 2 / (length + 1))
/** Wilder's average, which RSI and ATR use. It reacts more slowly than an EMA. */
export const rma = (values: Values, length: number) => weighted(values, length, 1 / length)

/** The standard deviation of the last values from their average. */
export function deviation(values: Values, length: number): Values {
  return sma(values, length).map((mean, i) => {
    if (mean === null) return null
    const last = values.slice(i + 1 - length, i + 1)
    return Math.sqrt(last.reduce<number>((sum, v) => sum + ((v ?? 0) - mean) ** 2, 0) / length)
  })
}

/** Calculates with two lines, wherever both have a value. */
export const combine = (a: Values, b: Values, f: (a: number, b: number) => number): Values =>
  a.map((x, i) => {
    const y = b[i] ?? null
    return x === null || y === null ? null : f(x, y)
  })

export const SOURCES = { close: 'Close', open: 'Open', high: 'High', low: 'Low', hl2: '(H + L) / 2', hlc3: '(H + L + C) / 3', ohlc4: '(O + H + L + C) / 4' }

export function pricesOf(bars: PriceBar[], source: string): number[] {
  switch (source) {
    case 'open':
    case 'high':
    case 'low':
      return bars.map((b) => b[source])
    case 'hl2':
      return bars.map((b) => (b.high + b.low) / 2)
    case 'hlc3':
      return bars.map((b) => (b.high + b.low + b.close) / 3)
    case 'ohlc4':
      return bars.map((b) => (b.open + b.high + b.low + b.close) / 4)
    default:
      return bars.map((b) => b.close)
  }
}

export function rsi(prices: number[], length: number): Values {
  const changes = prices.map((p, i) => (i === 0 ? null : p - (prices[i - 1] ?? p)))
  const gains = rma(changes.map((c) => c && Math.max(0, c)), length)
  const losses = rma(changes.map((c) => c && Math.max(0, -c)), length)
  return combine(gains, losses, (gain, loss) => (gain + loss === 0 ? 50 : (100 * gain) / (gain + loss)))
}

/** The range of each bar, together with the gap to the one before. */
export const trueRanges = (bars: PriceBar[]) =>
  bars.map((b, i) => {
    const before = bars[i - 1]?.close ?? b.close
    return Math.max(b.high, before) - Math.min(b.low, before)
  })

/** A line below a rising price or above a falling one. It never moves away from the price, until that breaks through. */
export function superTrend(bars: PriceBar[], length: number, factor: number): { up: Values; down: Values } {
  const ranges = rma(trueRanges(bars), length)
  const up: Values = []
  const down: Values = []
  let before: { lower: number; upper: number; close: number; rises: boolean } | null = null
  bars.forEach((b, i) => {
    const range = ranges[i] ?? null
    if (range === null) {
      up.push(null)
      down.push(null)
      return
    }
    let lower = (b.high + b.low) / 2 - factor * range
    let upper = (b.high + b.low) / 2 + factor * range
    let rises = false
    if (before) {
      if (before.close >= before.lower) lower = Math.max(lower, before.lower)
      if (before.close <= before.upper) upper = Math.min(upper, before.upper)
      rises = before.rises ? b.close >= lower : b.close > upper
    }
    up.push(rises ? lower : null)
    down.push(rises ? null : upper)
    before = { lower, upper, close: b.close, rises }
  })
  return { up, down }
}

const DAY = 24 * 3600

/** What takers bought minus what they sold, added up. */
export function volumeDelta(bars: PriceBar[], reset: string): Values {
  // Days begin at midnight UTC, and weeks on Monday. The first day of 1970 was a Thursday.
  const periodOf = (time: number) => (reset === 'day' ? Math.floor(time / DAY) : reset === 'week' ? Math.floor((time / DAY + 3) / 7) : 0)
  let sum = 0
  return bars.map((b, i) => {
    if (periodOf(b.time) !== periodOf(bars[i - 1]?.time ?? b.time)) sum = 0
    sum += 2 * (b.bought ?? b.volume / 2) - b.volume
    return sum
  })
}
