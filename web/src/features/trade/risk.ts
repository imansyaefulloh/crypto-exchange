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
