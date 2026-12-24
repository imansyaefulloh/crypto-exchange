import { Link } from 'react-router'
import { Pnl } from '../../components/table'
import { formatUsdt } from '../../lib/format'
import { useBalance } from './api'
import { Panel } from './Panel'

/** What the margin is used for. Changing a position happens on the trade page. */
export function OpenPositions() {
  const positions = useBalance().data?.positions ?? []
  if (positions.length === 0) return null
  return (
    <Panel title="Open positions">
      <ul className="-my-2 divide-y divide-line text-sm tabular-nums">
        {positions.map((p) => (
          <li key={p.symbol}>
            <Link
              to={`/trade/${p.symbol}`}
              className="-mx-2 grid grid-cols-2 items-center gap-x-4 gap-y-1 rounded px-2 py-3 hover:bg-line/50 sm:grid-cols-[1fr_1fr_1fr_auto]"
            >
              <span>
                <span className="block font-medium">{p.symbol}</span>
                <span className={p.side === 'long' ? 'text-buy' : 'text-sell'}>
                  {p.side === 'long' ? 'Long' : 'Short'} {p.leverage}x
                </span>
                {p.closing && <span className="ml-2 text-muted">Closing…</span>}
              </span>
              <span className="text-right">
                <span className="block text-xs text-muted">Margin</span>
                <span>{formatUsdt(p.margin)}</span>
              </span>
              <span className="max-sm:col-start-2 text-right">
                <span className="block text-xs text-muted">Unrealized PnL</span>
                <Pnl value={p.unrealized_pnl}>{formatUsdt(p.unrealized_pnl)}</Pnl>
              </span>
              <svg aria-hidden="true" viewBox="0 0 16 16" className="size-4 fill-none stroke-muted max-sm:hidden" strokeWidth="1.5">
                <path d="m6 3 5 5-5 5" />
              </svg>
            </Link>
          </li>
        ))}
      </ul>
    </Panel>
  )
}
