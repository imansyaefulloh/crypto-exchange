import { orderCost, parseUnits, sumDecimals, toDecimal } from '../../../lib/decimal'
import type { Fill } from '../../history/api'
import type { Position } from '../../wallet/api'
import type { Market, NewOrder, Order, Side } from '../api'
import { affordable } from '../risk'
import { profitAt } from '../triggers'

/** Which of the user's trades are on the chart. */
export interface Shown {
  orders: boolean
  positions: boolean
  history: boolean
  liquidation: boolean
}

export const SHOWN: Record<keyof Shown, string> = {
  orders: 'Open orders',
  positions: 'Positions',
  history: 'Order history',
  liquidation: 'Liquidation price',
}

/** Only what somebody has unchecked is hidden. */
export function parseShown(text: string | null): Shown {
  let saved: Partial<Record<keyof Shown, unknown>> | null = null
  try {
    saved = JSON.parse(text ?? '{}') as typeof saved
  } catch {
    // Then it is as if nothing was saved.
  }
  const isOn = (name: keyof Shown) => saved?.[name] !== false
  return { orders: isOn('orders'), positions: isOn('positions'), history: isOn('history'), liquidation: isOn('liquidation') }
}

// The same colors as in index.css. A canvas can't read them from there.
export const BUY = '#2ebd85'
export const SELL = '#f6637a'
const ORANGE = '#ff9800'

interface Line {
  id: string
  price: number
  color: string
}

export type TradeLine = Line &
  (
    | { kind: 'position' | 'liquidation' }
    | { kind: 'take_profit' | 'stop_loss'; /** Before fees, in USDT. */ profit: string }
    | { kind: 'order'; order: Order; /** What is still open. */ rest: string }
  )

/** The lines of one market, the most important ones first. */
export function tradeLines(shown: Shown, market: Market, position: Position | undefined, orders: Order[]): TradeLine[] {
  const lines: TradeLine[] = []
  const units = (text: string, decimals: number) => parseUnits(text, decimals) ?? 0n
  if (position && shown.positions) {
    lines.push({ id: 'position', kind: 'position', price: Number(position.entry_price), color: position.side === 'long' ? BUY : SELL })
  }
  if (position?.liquidation_price && shown.liquidation) {
    lines.push({ id: 'liquidation', kind: 'liquidation', price: Number(position.liquidation_price), color: ORANGE })
  }
  if (!shown.orders) return lines
  for (const kind of ['take_profit', 'stop_loss'] as const) {
    const price = position?.[kind]
    if (!price) continue
    // An average entry price can have more decimals than the market.
    const decimals = Math.max(...[price, position.entry_price].map((p) => p.split('.')[1]?.length ?? 0))
    const change = profitAt(units(price, decimals), {
      side: position.side, entry: units(position.entry_price, decimals), quantity: units(position.quantity, market.quantity_decimals),
      now: 0n, take: 0n, stop: 0n, liquidation: 0n,
    })
    // Every extra decimal of the price is one more of the result.
    const profit = toDecimal(change, 6 + decimals - market.price_decimals)
    lines.push({ id: kind, kind, price: Number(price), color: kind === 'take_profit' ? BUY : SELL, profit })
  }
  for (const order of orders) {
    // The exchange itself sent the order of a liquidation.
    if (order.reason === 'liquidation') continue
    const rest = units(order.quantity, market.quantity_decimals) - units(order.filled, market.quantity_decimals)
    lines.push({
      id: order.id, kind: 'order', price: Number(order.price), color: order.side === 'buy' ? BUY : SELL,
      order, rest: toDecimal(rest, market.quantity_decimals),
    })
  }
  return lines
}

export interface FillMark {
  /** The number of the bar. */
  bar: number
  side: Side
  quantity: string
  /** The average. */
  price: string
}

/** One mark for everything that was bought within a bar, and one for everything sold. */
export function fillMarks(fills: Fill[], bars: { time: number }[], market: Pick<Market, 'price_decimals' | 'quantity_decimals'>): FillMark[] {
  const sums = new Map<string, { bar: number; side: Side; quantity: bigint; value: bigint }>()
  for (const fill of fills) {
    const time = Date.parse(fill.created_at) / 1000
    const bar = bars.findLastIndex((b) => b.time <= time)
    if (bar < 0) continue
    const quantity = parseUnits(fill.quantity, market.quantity_decimals) ?? 0n
    const value = quantity * (parseUnits(fill.price, market.price_decimals) ?? 0n)
    const key = `${String(bar)} ${fill.side}`
    const sum = sums.get(key) ?? { bar, side: fill.side, quantity: 0n, value: 0n }
    sums.set(key, { ...sum, quantity: sum.quantity + quantity, value: sum.value + value })
  }
  return [...sums.values()]
    .filter((s) => s.quantity > 0n)
    .sort((a, b) => a.bar - b.bar || (a.side < b.side ? -1 : 1))
    .map(({ bar, side, quantity, value }) => ({
      bar, side,
      quantity: toDecimal(quantity, market.quantity_decimals),
      price: toDecimal((value + quantity / 2n) / quantity, market.price_decimals),
    }))
}

/**
 * Moves the middles of labels apart, so that nothing covers a button. The order
 * stays the same. The top belongs to something else.
 */
export function spread(middles: number[], gap: number, height: number, top = 0): number[] {
  const order = middles.map((_, i) => i).sort((a, b) => (middles[a] ?? 0) - (middles[b] ?? 0))
  const result = [...middles]
  let next = top + gap / 2
  for (const i of order) {
    result[i] = Math.max(result[i] ?? 0, next)
    next = result[i] + gap
  }
  next = height - gap / 2
  for (const i of order.reverse()) {
    result[i] = Math.max(gap / 2, Math.min(result[i] ?? 0, next))
    next = result[i] - gap
  }
  return result
}

export interface FlipPlan {
  close: NewOrder
  /** Null when no money would be left for it. */
  open: NewOrder | null
}

/**
 * The two orders of a flip. One order of twice the size would need its margin
 * before the old position has returned its own.
 */
export function flipPlan(position: Position, market: Market, available: string, bestBid: string | undefined): FlipPlan {
  const side: Side = position.side === 'long' ? 'sell' : 'buy'
  const order = { symbol: market.symbol, side, type: 'market' as const }
  const price = (text: string | undefined) => parseUnits(text ?? '0', market.price_decimals) ?? 0n
  const mark = price(market.mark_price)
  const quantity = parseUnits(position.quantity, market.quantity_decimals) ?? 0n
  // The highest price at which it can fill, as in the order form.
  const band = side === 'buy' ? (mark * 101n) / 100n : (mark * 99n + 99n) / 100n
  const worst = side === 'sell' && price(bestBid) > band ? price(bestBid) : band
  const { fee } = orderCost(worst, quantity, position.leverage, market.taker_fee)
  // Below zero, there is nothing left. The mark price also moves a little until then.
  const money = parseUnits(sumDecimals([available, position.margin, position.unrealized_pnl, toDecimal(-fee, 6)]), 6) ?? 0n
  const most = affordable((money * 995n) / 1000n, worst, position.leverage, market.taker_fee)
  const opened = most < quantity ? most : quantity
  return {
    close: { ...order, quantity: position.quantity, reduce_only: true },
    open: opened > 0n ? { ...order, quantity: toDecimal(opened, market.quantity_decimals), reduce_only: false } : null,
  }
}
