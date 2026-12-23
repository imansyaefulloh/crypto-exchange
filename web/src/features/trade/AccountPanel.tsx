import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { Pnl } from '../../components/table'
import { sumDecimals } from '../../lib/decimal'
import { formatUsdt } from '../../lib/format'
import { useBalance } from '../wallet/api'

interface Props {
  /** On a wide screen, only a strip with a button is left. */
  hidden: boolean
  onToggle: () => void
}

/** What the user has. Every position has its own margin, so there is no common ratio. */
export function AccountPanel({ hidden, onToggle }: Props) {
  const { data } = useBalance()
  const profit = sumDecimals(data?.positions.map((p) => p.unrealized_pnl) ?? [])
  const total = data && sumDecimals([data.available, data.in_orders, data.in_positions, profit])
  const label = hidden ? 'Show the account' : 'Hide the account'
  return (
    <section aria-label="Account" className={`rounded bg-panel p-4 text-xs ${hidden ? 'xl:px-0.5' : ''}`}>
      <div className={`mb-3 flex items-center justify-between ${hidden ? 'xl:justify-center' : ''}`}>
        <h2 className={`text-sm font-semibold ${hidden ? 'xl:hidden' : ''}`}>Account</h2>
        <button
          type="button"
          title={label}
          aria-label={label}
          className="-my-1 flex size-6 items-center justify-center rounded text-muted hover:bg-line hover:text-inherit max-xl:hidden"
          onClick={onToggle}
        >
          <svg aria-hidden="true" viewBox="0 0 16 16" className={`size-4 ${hidden ? 'rotate-180' : ''}`} fill="none" stroke="currentColor" strokeWidth="1.5">
            <path d="M7.5 3 2.5 8l5 5M13 3 8 8l5 5" />
          </svg>
        </button>
      </div>
      <dl className={`space-y-2 ${hidden ? 'xl:hidden' : ''}`}>
        <Row label="Total value">{total && formatUsdt(total)}</Row>
        <Row label="Unrealized PnL">{data && <Pnl value={profit}>{formatUsdt(profit)}</Pnl>}</Row>
        <Row label="Available">{data && formatUsdt(data.available)}</Row>
        <Row label="In orders">{data && formatUsdt(data.in_orders)}</Row>
        <Row label="In positions">{data && formatUsdt(data.in_positions)}</Row>
      </dl>
      <Link to="/wallet" className={`mt-4 block rounded bg-line py-1.5 text-center font-medium ${hidden ? 'xl:hidden' : ''}`}>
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
