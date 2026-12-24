import type { ReactNode } from 'react'
import { Pnl } from '../../components/table'
import { sumDecimals } from '../../lib/decimal'
import { formatDecimal, formatUsdt } from '../../lib/format'
import { addUp, useBalance, type Balance } from './api'
import { LoadError, Panel, Placeholder } from './Panel'

const PARTS = [
  { key: 'available', label: 'Available', color: 'bg-accent' },
  { key: 'in_orders', label: 'Reserved for orders', color: 'bg-slate-300' },
  { key: 'in_positions', label: 'Margin in positions', color: 'bg-slate-500' },
] as const

/** Everything the user has, and where it is. */
export function BalancePanel() {
  const balance = useBalance()
  const { data } = balance
  const sums = data && addUp(data)
  return (
    <Panel title="Balance">
      <LoadError query={balance} />
      {balance.isPending && <p className="sr-only">Loading…</p>}
      {(data || balance.isPending) && (
        <>
          <dl className="flex flex-wrap items-end justify-between gap-x-8 gap-y-3 tabular-nums">
            <div>
              <dt className="text-sm text-muted">Total value</dt>
              <dd className="text-3xl font-semibold sm:text-4xl">
                {sums ? (
                  <>
                    {formatDecimal(sums.total, 2)} <span className="text-base font-normal text-muted">USDT</span>
                  </>
                ) : (
                  <Placeholder className="my-1 h-8 w-56" />
                )}
              </dd>
            </div>
            <div className="sm:text-right">
              <dt className="text-sm text-muted">Unrealized PnL</dt>
              <dd className="text-lg font-medium">
                {sums ? <Pnl value={sums.profit}>{formatUsdt(sums.profit)}</Pnl> : <Placeholder className="my-1 h-5 w-28" />}
              </dd>
            </div>
          </dl>
          <Parts balance={data} />
        </>
      )}
    </Panel>
  )
}

function Parts({ balance }: { balance: Balance | undefined }) {
  // Only for drawing and whole percents, where a rounded number is good enough.
  const whole = balance ? Number(sumDecimals(PARTS.map((p) => balance[p.key]))) : 0
  const share = (value: string) => (whole > 0 ? (100 * Number(value)) / whole : 0)
  return (
    <>
      <div aria-hidden="true" className="mt-6 mb-4 flex h-2 gap-0.5 overflow-hidden rounded-full bg-line">
        {balance &&
          PARTS.filter((p) => share(balance[p.key]) > 0).map((p) => (
            <span key={p.key} className={`min-w-1 ${p.color}`} style={{ flexGrow: share(balance[p.key]), flexBasis: 0 }} />
          ))}
      </div>
      <dl className="divide-y divide-line text-sm tabular-nums">
        {PARTS.map((p) => (
          <Part key={p.key} label={p.label} color={p.color} share={balance && percent(share(balance[p.key]))}>
            {balance ? formatUsdt(balance[p.key]) : <Placeholder className="h-5 w-28" />}
          </Part>
        ))}
      </dl>
    </>
  )
}

function Part({ label, color, share, children }: { label: string; color: string; share: string | undefined; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-x-3 py-3 last:pb-0">
      <dt className="flex grow items-center gap-2 text-muted">
        <span aria-hidden="true" className={`size-2 rounded-full ${color}`} />
        {label}
      </dt>
      <dd className="font-medium">{children}</dd>
      <dd className="w-10 text-right text-muted">{share}</dd>
    </div>
  )
}

/** A small part is still there, so it is never called 0%. */
const percent = (share: number) => (share > 0 && share < 1 ? '<1%' : `${share.toFixed(0)}%`)
