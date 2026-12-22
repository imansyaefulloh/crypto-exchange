import { NavLink, Navigate, useParams } from 'react-router'
import { PagedTable, Pnl, SideLabel } from '../../components/table'
import { formatDecimal, formatTime, formatUsdt } from '../../lib/format'
import { explainReason } from '../trade/reasons'
import { useFillHistory, useOrderHistory } from './api'

const LISTS = { orders: { title: 'Orders', List: Orders }, fills: { title: 'Fills', List: Fills } }

export function HistoryPage() {
  const { list = '' } = useParams()
  if (!Object.hasOwn(LISTS, list)) return <Navigate to="/history/orders" replace />
  const { List } = LISTS[list as keyof typeof LISTS]
  return (
    <div className="mx-auto mt-6 max-w-5xl space-y-4">
      <h1 className="text-xl font-semibold">History</h1>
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

function Orders() {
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
            {o.reduce_only && <span className="text-muted"> · Reduce only</span>}
            {o.reason && <p className="text-xs text-muted">{explainReason(o.reason)}</p>}
          </td>
        </tr>
      ))}
    />
  )
}

function Fills() {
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
