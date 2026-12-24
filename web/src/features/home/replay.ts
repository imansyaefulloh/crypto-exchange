import type { Side } from '../trade/api'
import type { Candle } from '../trade/candles'

// What would have happened to a position that was opened when the day began.
// This is only for display, so ordinary numbers are exact enough.

/** Where the margin plus the profit equals the maintenance margin, as in the engine. */
export function liquidationPrice(entry: number, side: Side, leverage: number, maintenance: number): number {
  return side === 'buy' ? (entry * (1 - 1 / leverage)) / (1 - maintenance) : (entry * (1 + 1 / leverage)) / (1 + maintenance)
}

interface Trade {
  candles: Candle[]
  last: string | null
  side: Side
  leverage: number
  maintenanceRate: string
}

export function replay({ candles, last, side, leverage, maintenanceRate }: Trade) {
  const [first] = candles
  if (!first || !last) return null
  const [entry, now] = [Number(first.open), Number(last)]
  const liquidation = liquidationPrice(entry, side, leverage, Number(maintenanceRate))
  const reached = (price: number) => (side === 'buy' ? price <= liquidation : price >= liquidation)
  let end = candles.findIndex((c) => reached(Number(side === 'buy' ? c.low : c.high)))
  // The live price can be newer than the last candle.
  if (end < 0 && reached(now)) end = candles.length - 1
  const ending = candles[end]
  return {
    entry,
    liquidation,
    /** The candle that liquidates the position, or null when it survives. */
    end: ending ? end : null,
    /** How long it lasts at most, until the end of that candle. */
    minutes: ending ? (Date.parse(ending.time) - Date.parse(first.time)) / 60_000 + 15 : null,
    /** The profit or loss as a part of the margin, before fees and funding. */
    change: ((side === 'buy' ? 1 : -1) * leverage * (now - entry)) / entry,
  }
}

export function duration(minutes: number): string {
  const unit = (n: number, name: string) => (n === 0 ? '' : `${String(n)} ${name}${n === 1 ? '' : 's'}`)
  return [unit(Math.floor(minutes / 60), 'hour'), unit(minutes % 60, 'minute')].filter(Boolean).join(' ')
}
