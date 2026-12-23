import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { Pnl } from '../../components/table'
import { sumDecimals } from '../../lib/decimal'
import { formatUsdt } from '../../lib/format'
import { useBalance } from '../wallet/api'

/** What the user has. Every position has its own margin, so there is no common ratio. */
export function AccountPanel() {
  const { data } = useBalance()
  const profit = sumDecimals(data?.positions.map((p) => p.unrealized_pnl) ?? [])
  const total = data && sumDecimals([data.available, data.in_orders, data.in_positions, profit])
  return (
    <section aria-label="Account" className="rounded bg-panel p-4 text-xs">
      <h2 className="mb-3 text-sm font-semibold">Account</h2>
      <dl className="space-y-2">
        <Row label="Total value">{total && formatUsdt(total)}</Row>
        <Row label="Unrealized PnL">{data && <Pnl value={profit}>{formatUsdt(profit)}</Pnl>}</Row>
        <Row label="Available">{data && formatUsdt(data.available)}</Row>
        <Row label="In orders">{data && formatUsdt(data.in_orders)}</Row>
        <Row label="In positions">{data && formatUsdt(data.in_positions)}</Row>
      </dl>
      <Link to="/wallet" className="mt-4 block rounded bg-line py-1.5 text-center font-medium">
        Deposit
      </Link>
    </section>
  )
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-wrap justify-between gap-x-2">
      <dt className="text-muted">{label}</dt>
      <dd className="tabular-nums">{children ?? '–'}</dd>
    </div>
  )
}
