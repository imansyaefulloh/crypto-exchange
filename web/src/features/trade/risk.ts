import { parseUnits } from '../../lib/decimal'
import type { Position } from '../wallet/api'

/**
 * How much of the remaining money must stay in the position, in percent. The
 * engine liquidates at 100%. This is only for display, so ordinary numbers are
 * exact enough.
 */
export function marginRatio(p: Pick<Position, 'quantity' | 'mark_price' | 'margin' | 'unrealized_pnl'>, maintenanceRate: string): number {
  const left = Number(p.margin) + Number(p.unrealized_pnl)
  const needed = Number(p.quantity) * Number(p.mark_price) * Number(maintenanceRate)
  return left <= needed ? 100 : (100 * needed) / left
}

/**
 * The largest quantity whose margin and fee fit into the money, both in their
 * smallest units. The engine rounds each of the two up, hence the 2.
 */
export function affordable(money: bigint, price: bigint, leverage: number, feeRate: string): bigint {
  if (price <= 0n || money <= 2n) return 0n
  const [million, times] = [1_000_000n, BigInt(leverage)]
  const fee = parseUnits(feeRate, 6) ?? 0n
  return ((money - 2n) * million * times) / (price * 100n * (million + times * fee))
}
