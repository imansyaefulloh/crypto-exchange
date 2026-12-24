import { Button } from '../../../components/form'
import { Dialog } from '../../../components/Dialog'
import { orderCost, parseUnits, toDecimal } from '../../../lib/decimal'
import { formatDecimal, formatUsdt } from '../../../lib/format'
import type { Position } from '../../wallet/api'
import type { Market } from '../api'
import type { FlipPlan } from './trades'

interface Props {
  position: Position
  market: Market
  plan: FlipPlan
  onFlip: () => void
  onClose: () => void
}

/** A flip trades twice at once, so it asks first. */
export function FlipDialog({ position, market, plan, onFlip, onClose }: Props) {
  const coin = market.symbol.replace('USDT-PERP', '')
  const other = position.side === 'long' ? 'short' : 'long'
  const size = (quantity: string) => `${formatDecimal(quantity, market.quantity_decimals)} ${coin}`
  const mark = parseUnits(market.mark_price, market.price_decimals) ?? 0n
  const fee = [plan.close, plan.open].reduce(
    (sum, order) => sum + orderCost(mark, parseUnits(order?.quantity ?? '0', market.quantity_decimals) ?? 0n, 1, market.taker_fee).fee,
    0n,
  )
  const smaller = plan.open !== null && plan.open.quantity !== plan.close.quantity
  return (
    <Dialog title="Flip your position?" onClose={onClose}>
      <dl className="space-y-2">
        <Row label={`Close your ${position.side}`}>{size(plan.close.quantity)}</Row>
        <Row label={`Open a ${other} at ${String(position.leverage)}x`}>{plan.open ? size(plan.open.quantity) : '–'}</Row>
        <Row label="Price">{`Market, about ${formatDecimal(market.mark_price, market.price_decimals)}`}</Row>
        <Row label="Fees, about">{formatUsdt(toDecimal(fee, 6))}</Row>
      </dl>
      {smaller && <p>Your money is enough for {size(plan.open?.quantity ?? '0')} on the other side.</p>}
      {!plan.open && <p>After closing, you wouldn't have enough money to open the other side. You can only close it.</p>}
      <p className="text-muted">
        {(position.take_profit ?? position.stop_loss) && 'Your take-profit and stop-loss end with the old position. '}
        Your open orders stay.
      </p>
      <div className="flex items-center gap-4">
        <Button type="button" data-autofocus disabled={!plan.open} onClick={onFlip}>
          Flip to {other}
        </Button>
        <button type="button" onClick={onClose}>
          Cancel
        </button>
      </div>
    </Dialog>
  )
}

function Row({ label, children }: { label: string; children: string }) {
  return (
    <div className="flex justify-between gap-4">
      <dt className="text-muted">{label}</dt>
      <dd className="tabular-nums">{children}</dd>
    </div>
  )
}
