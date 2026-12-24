import type { ChartType } from './chartTypes'
import type { Bar } from './drawings/types'

/** What the chart draws at one place. Most types only need a bar. */
export interface PriceBar extends Bar {
  /** The part of the volume that takers bought, if we know it. */
  bought?: number
  /** Kagi: whether the line begins thick, and the price where that changes. */
  thick?: boolean
  turn?: number
  /** Point & figure: the height of one X or O. */
  box?: number
}

/** More bricks than this would make the chart slow, and nobody could read them. */
const MAX_BRICKS = 1000
const REVERSAL = 3

/** Averages every candle with the one before, so that trends are easier to see. */
function heikinAshi(candles: PriceBar[]): PriceBar[] {
  const result: PriceBar[] = []
  for (const c of candles) {
    const before = result.at(-1)
    const open = before ? (before.open + before.close) / 2 : (c.open + c.close) / 2
    const close = (c.open + c.high + c.low + c.close) / 4
    result.push({ ...c, open, close, high: Math.max(c.high, open, close), low: Math.min(c.low, open, close) })
  }
  return result
}

/**
 * How far the price must move for the next brick: the average true range of the
 * last 14 finished candles. After a crash in a quiet market, that would be
 * thousands of bricks, so then they are larger.
 */
export function brickSize(candles: Bar[], tick: number): number {
  const finished = candles.length > 1 ? candles.slice(0, -1) : candles
  const ranges = finished.map((c, i) => {
    const before = finished[i - 1]?.close ?? c.open
    return Math.max(c.high, before) - Math.min(c.low, before)
  })
  const last = ranges.slice(-14)
  const average = last.reduce((sum, r) => sum + r, 0) / Math.max(1, last.length)
  const path = candles.reduce((sum, c, i) => sum + Math.abs(c.close - (candles[i - 1]?.close ?? c.close)), 0)
  return clean(Math.max(1, Math.round(Math.max(average, path / MAX_BRICKS) / tick)) * tick)
}

/** Without it, 3 * 0.1 would be 0.30000000000000004. */
const clean = (price: number) => Number(price.toFixed(8))

type Prices = Omit<PriceBar, 'time' | 'volume'>
const between = (open: number, close: number): Prices => ({ open, close, high: Math.max(open, close), low: Math.min(open, close) })

/**
 * For the types where only the price counts, and not the time. For every
 * closing price, "next" returns new bars, or changes the last one.
 */
function byPrice(candles: PriceBar[], length: number, next: (price: number, last: PriceBar | undefined, bars: PriceBar[]) => Prices[]): PriceBar[] {
  const bars: PriceBar[] = []
  let volume = 0
  let bought = 0
  for (const c of candles) {
    const added = next(c.close, bars.at(-1), bars)
    // The chart needs a different time for each bar. They all stay within their
    // candle, and a month can be shorter than its usual length.
    const step = (0.9 * length) / Math.max(1, added.length)
    added.forEach((b, i) => bars.push({ ...b, time: c.time + i * (Math.floor(step) || step), volume: 0, bought: 0 }))
    volume += c.volume
    bought += c.bought ?? c.volume / 2
    const last = bars.at(-1)
    if (last) {
      last.volume += volume
      last.bought = (last.bought ?? 0) + bought
      volume = 0
      bought = 0
    }
  }
  const [first] = candles
  // The price hasn't moved enough yet. A dash is better than an empty chart.
  return bars.length > 0 || !first ? bars : [{ ...between(first.close, first.close), time: first.time, volume, bought }]
}

/** Bricks of the same height. Turning around takes two of them. */
function renko(candles: PriceBar[], length: number, box: number) {
  const start = Math.round((candles[0]?.close ?? 0) / box) * box
  return byPrice(candles, length, (price, last) => {
    const high = last?.high ?? start
    const low = last?.low ?? start
    const up = Math.floor((price - high) / box + 1e-6)
    const down = Math.floor((low - price) / box + 1e-6)
    if (up > 0) return Array.from({ length: up }, (_, i) => between(clean(high + i * box), clean(high + (i + 1) * box)))
    return Array.from({ length: Math.max(0, down) }, (_, i) => between(clean(low - i * box), clean(low - (i + 1) * box)))
  })
}

/** A new line for every new high or low. Turning around must break the last three. */
function lineBreak(candles: PriceBar[], length: number) {
  const start = candles[0]?.close ?? 0
  return byPrice(candles, length, (price, last, bars) => {
    if (!last) return price === start ? [] : [between(start, price)]
    const three = bars.slice(-REVERSAL)
    if (price > Math.max(...three.map((b) => b.high))) return [between(last.high, price)]
    if (price < Math.min(...three.map((b) => b.low))) return [between(last.low, price)]
    return []
  })
}

/** One line that turns around when the price does. */
function kagi(candles: PriceBar[], length: number, reversal: number) {
  const start = candles[0]?.close ?? 0
  const bars = byPrice(candles, length, (price, last) => {
    if (!last) return Math.abs(price - start) >= reversal ? [between(start, price)] : []
    const direction = Math.sign(last.close - last.open)
    const move = (price - last.close) * direction
    if (move > 0) Object.assign(last, between(last.open, price))
    return move <= -reversal ? [between(last.close, price)] : []
  })
  // It gets thick above the last high, and thin below the last low.
  let thick = (bars[0]?.close ?? 0) > (bars[0]?.open ?? 0)
  return bars.map((bar, i) => {
    const before = bars[i - 1]
    const result: PriceBar = { ...bar, thick }
    // The line before began at the last high or low.
    if (before && (thick ? bar.close < before.open && bar.close < bar.open : bar.close > before.open && bar.close > bar.open)) {
      result.turn = before.open
      thick = !thick
    }
    return result
  })
}

/** Columns of X while the price rises, and of O while it falls. Turning around takes three boxes. */
function pointFigure(candles: PriceBar[], length: number, box: number) {
  const start = Math.round((candles[0]?.close ?? 0) / box)
  // From here on, prices are whole numbers of boxes.
  const column = (from: number, to: number): Prices => ({ ...between(clean(from * box), clean(to * box)), box })
  return byPrice(candles, length, (price, last) => {
    const up = Math.floor(price / box + 1e-6)
    const down = Math.ceil(price / box - 1e-6)
    if (!last) return up > start ? [column(start, up)] : down < start ? [column(start, down)] : []
    const from = Math.round(last.open / box)
    const to = Math.round(last.close / box)
    const rises = to > from
    if (rises ? up > to : down < to) Object.assign(last, column(from, rises ? up : down))
    if (rises && down <= to - REVERSAL) return [column(to - 1, down)]
    if (!rises && up >= to + REVERSAL) return [column(to + 1, up)]
    return []
  })
}

/** The bars that a chart type draws. "length" is a candle's length in seconds. */
export function priceBars(type: ChartType, candles: PriceBar[], length: number, tick: number): PriceBar[] {
  switch (type) {
    case 'heikinAshi':
      return heikinAshi(candles)
    case 'renko':
      return renko(candles, length, brickSize(candles, tick))
    case 'lineBreak':
      return lineBreak(candles, length)
    case 'kagi':
      return kagi(candles, length, brickSize(candles, tick))
    case 'pointFigure':
      return pointFigure(candles, length, brickSize(candles, tick))
    default:
      return candles
  }
}
