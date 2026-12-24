import type { ReactNode } from 'react'
import { Pnl, SideLabel } from '../../components/table'
import { formatDecimal, formatUsdt } from '../../lib/format'
import type { Order } from '../trade/api'
import { percent } from '../trade/funding'
import { explainReason } from '../trade/reasons'
import type { Fill, FundingPayment, Liquidation, Trigger } from './api'

/** One column of a list. The time and the market are in every list, so they aren't here. */
export interface Column<T> {
  title: string
  cell: (row: T) => ReactNode
  /** Numbers are aligned on the right, so that their digits can be compared. */
  number?: boolean
  /** Contains sentences, so its lines may break. */
  text?: boolean
}

const ORDER_STATUS = {
  pending: ['Pending', 'bg-muted'],
  open: ['Open', 'bg-accent'],
  partially_filled: ['Partly filled', 'bg-accent'],
  filled: ['Filled', 'bg-buy'],
  cancelled: ['Cancelled', 'bg-muted'],
  rejected: ['Rejected', 'bg-sell'],
} as const

const TRIGGER_STATUS = {
  active: ['Active', 'bg-accent'],
  triggered: ['Triggered', 'bg-buy'],
  cancelled: ['Cancelled', 'bg-muted'],
} as const

// Why a trigger ended without closing the position.
const TRIGGER_REASONS: Record<string, string> = {
  cancelled_by_user: 'You removed it.',
  replaced: 'You replaced it with another price.',
  other_triggered: 'The other trigger closed the position.',
  position_closed: 'The position was closed before.',
  liquidation: 'The position was liquidated before.',
}

function Status({ status: [title, color] }: { status: readonly [string, string] }) {
  return (
    <span className="whitespace-nowrap">
      <span aria-hidden="true" className={`mr-1.5 inline-block size-1.5 rounded-full align-middle ${color}`} />
      <span>{title}</span>
    </span>
  )
}

function PositionLabel({ side, quantity }: { side: 'long' | 'short'; quantity: string }) {
  return (
    <span className={side === 'long' ? 'text-buy' : 'text-sell'}>
      {side === 'long' ? 'Long' : 'Short'} {formatDecimal(quantity, 0)}
    </span>
  )
}

export const orderColumns: Column<Order>[] = [
  { title: 'Side', cell: (o) => <SideLabel side={o.side} /> },
  { title: 'Type', cell: (o) => (o.type === 'limit' ? 'Limit' : 'Market') },
  { title: 'Price', number: true, cell: (o) => (o.type === 'market' ? '–' : formatDecimal(o.price, 1)) },
  { title: 'Quantity', number: true, cell: (o) => formatDecimal(o.quantity, 0) },
  { title: 'Filled', number: true, cell: (o) => formatDecimal(o.filled, 0) },
  {
    title: 'Status',
    text: true,
    cell: (o) => (
      <>
        <Status status={ORDER_STATUS[o.status]} />
        {(o.take_profit || o.stop_loss) && (
          <span className="text-muted">
            {' '}
            · Take-profit {o.take_profit ? formatDecimal(o.take_profit, 1) : 'none'}, stop-loss{' '}
            {o.stop_loss ? formatDecimal(o.stop_loss, 1) : 'none'}
          </span>
        )}
        {o.reduce_only && <span className="text-muted"> · Reduce only</span>}
        {o.reason && <p className="text-xs text-muted">{explainReason(o.reason)}</p>}
      </>
    ),
  },
]

export const fillColumns: Column<Fill>[] = [
  { title: 'Side', cell: (f) => <SideLabel side={f.side} /> },
  { title: 'Role', cell: (f) => (f.role === 'maker' ? 'Maker' : 'Taker') },
  { title: 'Price', number: true, cell: (f) => formatDecimal(f.price, 1) },
  { title: 'Quantity', number: true, cell: (f) => formatDecimal(f.quantity, 0) },
  { title: 'Fee', number: true, cell: (f) => formatUsdt(f.fee) },
  { title: 'Realized PnL', number: true, cell: (f) => <Pnl value={f.realized_pnl}>{formatUsdt(f.realized_pnl)}</Pnl> },
]

export const triggerColumns: Column<Trigger>[] = [
  { title: 'Type', cell: (t) => (t.kind === 'take_profit' ? 'Take-profit' : 'Stop-loss') },
  { title: 'Price', number: true, cell: (t) => formatDecimal(t.price, 1) },
  {
    title: 'Status',
    text: true,
    cell: (t) => (
      <>
        <Status status={TRIGGER_STATUS[t.status]} />
        {t.reason && <p className="text-xs text-muted">{TRIGGER_REASONS[t.reason] ?? t.reason}</p>}
      </>
    ),
  },
]

export const fundingColumns: Column<FundingPayment>[] = [
  { title: 'Position', cell: (p) => <PositionLabel side={p.side} quantity={p.quantity} /> },
  { title: 'Mark price', number: true, cell: (p) => formatDecimal(p.mark_price, 1) },
  { title: 'Rate', number: true, cell: (p) => percent(p.rate) },
  { title: 'You received or paid', number: true, cell: (p) => <Pnl value={p.amount}>{formatUsdt(p.amount)}</Pnl> },
]

export const liquidationColumns: Column<Liquidation>[] = [
  { title: 'Position', cell: (l) => <PositionLabel side={l.side} quantity={l.quantity} /> },
  { title: 'Entry price', number: true, cell: (l) => formatDecimal(l.entry_price, 1) },
  { title: 'Mark price', number: true, cell: (l) => formatDecimal(l.mark_price, 1) },
  { title: 'Closed at', number: true, cell: (l) => (l.finished && l.close_price ? formatDecimal(l.close_price, 1) : 'In progress') },
  { title: 'Margin', number: true, cell: (l) => formatUsdt(l.margin) },
  { title: 'Loss', number: true, cell: (l) => <Pnl value={l.realized_pnl}>{formatUsdt(l.realized_pnl)}</Pnl> },
  { title: 'Paid by the fund', number: true, cell: (l) => formatUsdt(l.insured) },
  { title: 'Fee', number: true, cell: (l) => formatUsdt(l.fee) },
  { title: 'Returned', number: true, cell: (l) => formatUsdt(l.returned) },
]
