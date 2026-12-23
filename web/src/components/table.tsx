import type { ReactNode } from 'react'
import { ErrorMessage } from './form'

export function Table({ columns, children }: { columns: string[]; children: ReactNode }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full whitespace-nowrap text-xs">
        <thead className="text-left text-muted">
          <tr>
            {columns.map((title) => (
              <th key={title} className="pr-4 pb-1 font-normal">
                {title}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="tabular-nums [&_td]:py-2 [&_td]:pr-4 [&_tr]:border-t [&_tr]:border-line">{children}</tbody>
      </table>
    </div>
  )
}

/** The parts of an infinite query that a list needs. */
interface Paged {
  isPending: boolean
  isSuccess: boolean
  error: Error | null
  hasNextPage: boolean
  isFetchingNextPage: boolean
  fetchNextPage: () => Promise<unknown>
}

/** A table that can load older rows, with a text for every other state. */
export function PagedTable(props: { query: Paged; columns: string[]; rows: ReactNode[]; empty: string }) {
  const { query, columns, rows, empty } = props
  return (
    <>
      <ErrorMessage error={query.error?.message} />
      {query.isPending && <p className="text-muted">Loading…</p>}
      {query.isSuccess && rows.length === 0 && <p className="text-muted">{empty}</p>}
      {rows.length > 0 && <Table columns={columns}>{rows}</Table>}
      {query.hasNextPage && (
        <button
          type="button"
          className="mt-3 text-accent underline"
          disabled={query.isFetchingNextPage}
          onClick={() => void query.fetchNextPage()}
        >
          Show older
        </button>
      )}
    </>
  )
}

/** Profit in green with a plus, loss in red with a minus. */
export function Pnl({ value, children }: { value: string; children: string }) {
  const zero = /^-?0*\.?0*$/.test(value)
  if (zero) return <span>{children}</span>
  const loss = value.startsWith('-')
  return (
    <span className={loss ? 'text-sell' : 'text-buy'}>
      {loss ? '' : '+'}
      {children}
    </span>
  )
}

export function SideLabel({ side }: { side: 'buy' | 'sell' }) {
  return <span className={side === 'buy' ? 'text-buy' : 'text-sell'}>{side === 'buy' ? 'Buy' : 'Sell'}</span>
}
