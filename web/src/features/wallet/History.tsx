import { formatUsdt } from '../../lib/format'
import { useLedger, type LedgerEntry } from './api'
import { formatClock, formatDay } from './days'
import { LoadError, Panel, Placeholder } from './Panel'

const REASONS: Record<string, { title: string; icon: string }> = {
  deposit: { title: 'Deposit', icon: 'M8 3v8M4.5 7.5 8 11l3.5-3.5M3 13.5h10' },
  trade: { title: 'Trade', icon: 'M5 13V3M2.5 5.5 5 3l2.5 2.5M11 3v10M8.5 10.5 11 13l2.5-2.5' },
  liquidation: { title: 'Liquidation', icon: 'M8 2.5 14 13H2zM8 6.5v3M8 11.2v.1' },
}
const OTHER = 'M3 8h10'

export function History() {
  const ledger = useLedger()
  const entries = ledger.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <Panel title="History">
      <LoadError query={ledger} />
      {ledger.isPending && (
        <div className="space-y-3">
          <p className="sr-only">Loading…</p>
          {[1, 2, 3].map((n) => (
            <Placeholder key={n} className="h-8" />
          ))}
        </div>
      )}
      {ledger.isSuccess && entries.length === 0 && (
        <div className="py-8 text-center">
          <p className="font-medium">No activity yet.</p>
          <p className="mt-1 text-sm text-muted">Your first deposit will appear here.</p>
        </div>
      )}
      {entries.length > 0 && (
        <>
          <p className="-mt-2 mb-4 text-sm text-muted">
            A trade moves margin out of your wallet and back into it, together with its fee and profit or loss.
          </p>
          <Entries entries={entries} />
        </>
      )}
      {ledger.hasNextPage && (
        <button
          type="button"
          className="mt-4 w-full rounded-md bg-line py-2 text-sm font-medium hover:bg-slate-600 disabled:opacity-60"
          disabled={ledger.isFetchingNextPage}
          onClick={() => void ledger.fetchNextPage()}
        >
          Show older
        </button>
      )}
    </Panel>
  )
}

function Entries({ entries }: { entries: LedgerEntry[] }) {
  const days = new Map<string, LedgerEntry[]>()
  for (const entry of entries) {
    const day = formatDay(entry.created_at)
    days.set(day, [...(days.get(day) ?? []), entry])
  }
  return (
    <table className="w-full text-sm tabular-nums">
      <thead className="sr-only">
        <tr>
          <th scope="col">Time</th>
          <th scope="col">Type</th>
          <th scope="col">Amount</th>
        </tr>
      </thead>
      {[...days].map(([day, list]) => (
        <tbody key={day}>
          <tr>
            <th scope="rowgroup" colSpan={3} className="border-b border-line pt-4 pb-2 text-left text-xs font-medium text-muted">
              {day}
            </th>
          </tr>
          {list.map((entry) => (
            <Entry key={entry.id} entry={entry} />
          ))}
        </tbody>
      ))}
    </table>
  )
}

function Entry({ entry }: { entry: LedgerEntry }) {
  const { title, icon } = REASONS[entry.reason] ?? { title: entry.reason, icon: OTHER }
  const out = entry.amount.startsWith('-')
  return (
    <tr className="border-b border-line last:border-0">
      <td className="w-px py-3 pr-4 whitespace-nowrap text-muted">
        <time dateTime={entry.created_at}>{formatClock(entry.created_at)}</time>
      </td>
      <td className="py-3 pr-4">
        <span className="flex items-center gap-2.5">
          <span className="flex size-7 shrink-0 items-center justify-center rounded-full bg-line max-sm:hidden">
            <svg
              aria-hidden="true"
              viewBox="0 0 16 16"
              className={`size-4 fill-none ${entry.reason === 'liquidation' ? 'stroke-sell' : 'stroke-slate-300'}`}
              strokeWidth="1.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d={icon} />
            </svg>
          </span>
          {title}
        </span>
      </td>
      {/* Money that leaves isn't red, because margin is moved and not lost. */}
      <td className={`py-3 text-right font-medium whitespace-nowrap ${out ? '' : 'text-buy'}`}>
        {out ? '' : '+'}
        {formatUsdt(entry.amount)}
      </td>
    </tr>
  )
}
