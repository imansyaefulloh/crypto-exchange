import type { PositionSide } from '../wallet/api'

/** Prices and quantities as whole numbers. An empty price is zero. */
export interface Plan {
  side: PositionSide
  entry: bigint
  /** What the new prices are compared with: the entry of an order, or the mark price. */
  now: bigint
  quantity: bigint
  take: bigint
  stop: bigint
  /** Zero when the position can't be liquidated. */
  liquidation: bigint
}

/** Both prices are on the right side. The engine checks the same. */
export function fits({ side, now, take, stop }: Plan): boolean {
  if (side === 'long') return (take === 0n || take > now) && stop < now
  return take < now && (stop === 0n || stop > now)
}

/** The profit or loss at a price, without fees, in millionths of a USDT. */
export function profitAt(price: bigint, { side, entry, quantity }: Plan): bigint {
  const change = (price - entry) * quantity * 100n
  return side === 'long' ? change : -change
}

/** True when the liquidation comes first. */
export function stopIsTooLate({ side, stop, liquidation }: Plan): boolean {
  if (stop === 0n || liquidation === 0n) return false
  return side === 'long' ? stop <= liquidation : stop >= liquidation
}

/**
 * Where a new position would be liquidated: its value minus or plus the margin,
 * divided by one minus or plus the maintenance rate (in parts per million).
 */
export function liquidationPrice(side: PositionSide, entry: bigint, leverage: number, maintenance: bigint): bigint {
  const times = BigInt(leverage)
  if (side === 'long') return (entry * (times - 1n) * 1_000_000n) / (times * (1_000_000n - maintenance))
  const below = times * (1_000_000n + maintenance)
  return (entry * (times + 1n) * 1_000_000n + below - 1n) / below
}
