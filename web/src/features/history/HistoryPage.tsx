import { NavLink, Navigate, useParams } from 'react-router'
import { PageTitle } from '../../components/PageTitle'
import { PagedTable, Pnl, SideLabel } from '../../components/table'
import { formatDecimal, formatTime, formatUsdt } from '../../lib/format'
import { percent } from '../trade/funding'
import { explainReason } from '../trade/reasons'
import { useFillHistory, useLiquidationHistory, useFundingHistory, useOrderHistory, useTriggerHistory } from './api'

const LISTS = {
  orders: { title: 'Orders', List: Orders },
  triggers: { title: 'Take-profit and stop-loss', List: Triggers },
  fills: { title: 'Fills', List: Fills },
  funding: { title: 'Funding', List: Funding },
  liquidations: { title: 'Liquidations', List: Liquidations },
}

export function HistoryPage() {
  const { list = '' } = useParams()
  if (!Object.hasOwn(LISTS, list)) return <Navigate to="/history/orders" replace />
  const { title, List } = LISTS[list as keyof typeof LISTS]
  return (
    <div className="mx-auto mt-6 max-w-5xl space-y-4">
      <PageTitle tab={title}>History</PageTitle>
      <nav aria-label="History" className="flex gap-4">
        {Object.entries(LISTS).map(([name, { title }]) => (
          <NavLink
            key={name}
            to={`/history/${name}`}
            className={({ isActive }) => (isActive ? 'font-semibold text-accent' : 'text-muted')}
          >
            {title}
          </NavLink>
        ))}
      </nav>
      <section className="rounded-lg border border-line bg-panel p-4">
        <List />
      </section>
    </div>
  )
}

const STATUS = {
  pending: 'Pending',
  open: 'Open',
  partially_filled: 'Partly filled',
  filled: 'Filled',
  cancelled: 'Cancelled',
  rejected: 'Rejected',
}

export function Orders() {
  const query = useOrderHistory()
  const orders = query.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <PagedTable
      query={query}
      empty="You haven't placed any orders yet."
      columns={['Time', 'Market', 'Side', 'Type', 'Price', 'Quantity', 'Filled', 'Status']}
      rows={orders.map((o) => (
        <tr key={o.id}>
          <td>{formatTime(o.created_at)}</td>
          <td>{o.symbol}</td>
          <td>
            <SideLabel side={o.side} />
          </td>
          <td>{o.type === 'limit' ? 'Limit' : 'Market'}</td>
          <td>{o.type === 'market' ? '–' : formatDecimal(o.price, 1)}</td>
          <td>{formatDecimal(o.quantity, 0)}</td>
          <td>{formatDecimal(o.filled, 0)}</td>
          <td className="whitespace-normal">
            {STATUS[o.status]}
            {(o.take_profit || o.stop_loss) && (
              <span className="text-muted">
                {' '}
                · Take-profit {o.take_profit ? formatDecimal(o.take_profit, 1) : 'none'}, stop-loss{' '}
                {o.stop_loss ? formatDecimal(o.stop_loss, 1) : 'none'}
              </span>
            )}
            {o.reduce_only && <span className="text-muted"> · Reduce only</span>}
            {o.reason && <p className="text-xs text-muted">{explainReason(o.reason)}</p>}
          </td>
        </tr>
      ))}
    />
  )
}

export function Fills() {
  const query = useFillHistory()
  const fills = query.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <PagedTable
      query={query}
      empty="None of your orders has been filled yet."
      columns={['Time', 'Market', 'Side', 'Role', 'Price', 'Quantity', 'Fee', 'Realized PnL']}
      rows={fills.map((f) => (
        <tr key={f.id}>
          <td>{formatTime(f.created_at)}</td>
          <td>{f.symbol}</td>
          <td>
            <SideLabel side={f.side} />
          </td>
          <td>{f.role === 'maker' ? 'Maker' : 'Taker'}</td>
          <td>{formatDecimal(f.price, 1)}</td>
          <td>{formatDecimal(f.quantity, 0)}</td>
          <td>{formatUsdt(f.fee)}</td>
          <td>
            <Pnl value={f.realized_pnl}>{formatUsdt(f.realized_pnl)}</Pnl>
          </td>
        </tr>
      ))}
    />
  )
}

function Liquidations() {
  const query = useLiquidationHistory()
  const liquidations = query.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <PagedTable
      query={query}
      empty="None of your positions has been liquidated."
      columns={['Time', 'Market', 'Position', 'Entry price', 'Mark price', 'Closed at', 'Margin', 'Loss', 'Paid by the fund', 'Fee', 'Returned']}
      rows={liquidations.map((l) => (
        <tr key={l.id}>
          <td>{formatTime(l.created_at)}</td>
          <td>{l.symbol}</td>
          <td className={l.side === 'long' ? 'text-buy' : 'text-sell'}>
            {l.side === 'long' ? 'Long' : 'Short'} {formatDecimal(l.quantity, 0)}
          </td>
          <td>{formatDecimal(l.entry_price, 1)}</td>
          <td>{formatDecimal(l.mark_price, 1)}</td>
          <td>{l.finished && l.close_price ? formatDecimal(l.close_price, 1) : 'In progress'}</td>
          <td>{formatUsdt(l.margin)}</td>
          <td>
            <Pnl value={l.realized_pnl}>{formatUsdt(l.realized_pnl)}</Pnl>
          </td>
          <td>{formatUsdt(l.insured)}</td>
          <td>{formatUsdt(l.fee)}</td>
          <td>{formatUsdt(l.returned)}</td>
        </tr>
      ))}
    />
  )
}

const TRIGGER_STATUS = { active: 'Active', triggered: 'Triggered', cancelled: 'Cancelled' }

// Why a trigger ended without closing the position.
const TRIGGER_REASONS: Record<string, string> = {
  cancelled_by_user: 'You removed it.',
  replaced: 'You replaced it with another price.',
  other_triggered: 'The other trigger closed the position.',
  position_closed: 'The position was closed before.',
  liquidation: 'The position was liquidated before.',
}

function Triggers() {
  const query = useTriggerHistory()
  const triggers = query.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <PagedTable
      query={query}
      empty="You haven't set a take-profit or stop-loss yet."
      columns={['Set at', 'Market', 'Type', 'Price', 'Status', 'Last change']}
      rows={triggers.map((t) => (
        <tr key={t.id}>
          <td>{formatTime(t.created_at)}</td>
          <td>{t.symbol}</td>
          <td>{t.kind === 'take_profit' ? 'Take-profit' : 'Stop-loss'}</td>
          <td>{formatDecimal(t.price, 1)}</td>
          <td className="whitespace-normal">
            {TRIGGER_STATUS[t.status]}
            {t.reason && <p className="text-xs text-muted">{TRIGGER_REASONS[t.reason] ?? t.reason}</p>}
          </td>
          <td>{formatTime(t.updated_at)}</td>
        </tr>
      ))}
    />
  )
}

export function Funding() {
  const query = useFundingHistory()
  const payments = query.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <PagedTable
      query={query}
      empty="You have no funding payments yet. They happen every 8 hours while you have a position."
      columns={['Time', 'Market', 'Position', 'Mark price', 'Rate', 'You received or paid']}
      rows={payments.map((p) => (
        <tr key={p.id}>
          <td>{formatTime(p.created_at)}</td>
          <td>{p.symbol}</td>
          <td className={p.side === 'long' ? 'text-buy' : 'text-sell'}>
            {p.side === 'long' ? 'Long' : 'Short'} {formatDecimal(p.quantity, 0)}
          </td>
          <td>{formatDecimal(p.mark_price, 1)}</td>
          <td>{percent(p.rate)}</td>
          <td>
            <Pnl value={p.amount}>{formatUsdt(p.amount)}</Pnl>
          </td>
        </tr>
      ))}
    />
  )
}
