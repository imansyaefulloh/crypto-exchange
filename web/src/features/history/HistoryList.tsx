import type { InfiniteData, UseInfiniteQueryResult } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { Pnl } from '../../components/table'
import { formatTime, formatUsdt } from '../../lib/format'
import type { Page } from '../wallet/api'
import { formatClock, formatDay } from '../wallet/days'
import { LoadError, Placeholder } from '../wallet/Panel'
import type { Column } from './columns'

interface Row {
  id: string
  symbol: string
  created_at: string
}

export interface Total {
  title: string
  value: string
  /** Show it in green or red, with its sign. */
  signed?: boolean
}

interface Props<T extends Row> {
  query: UseInfiniteQueryResult<InfiniteData<Page<T>>>
  columns: Column<T>[]
  timeTitle?: string
  empty: string
  /** An empty list is good news, so it doesn't ask the user to trade. */
  goodWhenEmpty?: boolean
  symbol: string
  onShowAll: () => void
  totals?: (rows: T[]) => Total[]
}

/** One list of the history page, with something helpful for every state. */
export function HistoryList<T extends Row>({ query, columns, timeTitle = 'Time', empty, goodWhenEmpty = false, symbol, onShowAll, totals }: Props<T>) {
  const rows = query.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <>
      {totals && rows.length > 0 && <Totals totals={totals(rows)} count={rows.length} more={query.hasNextPage} />}
      <section aria-label="Results" className="rounded-lg border border-line bg-panel p-4 sm:px-6">
        <LoadError query={query} />
        {query.isPending && <Loading />}
        {query.isSuccess && rows.length === 0 && <Empty text={empty} good={goodWhenEmpty} symbol={symbol} onShowAll={onShowAll} />}
        {rows.length > 0 && <Days rows={rows} columns={columns} timeTitle={timeTitle} />}
        {query.hasNextPage && (
          <button
            type="button"
            className="mt-4 w-full rounded-md bg-line py-2 text-sm font-medium hover:bg-slate-600 disabled:opacity-60"
            disabled={query.isFetchingNextPage}
            onClick={() => void query.fetchNextPage()}
          >
            Show older
          </button>
        )}
      </section>
    </>
  )
}

function Totals({ totals, count, more }: { totals: Total[]; count: number; more: boolean }) {
  return (
    <div role="group" aria-label="Totals" className="flex flex-wrap items-end gap-x-10 gap-y-3 rounded-lg border border-line bg-panel px-4 py-3 sm:px-6">
      <dl className="grid grid-cols-2 gap-x-4 gap-y-3 sm:flex sm:gap-x-10">
        {totals.map(({ title, value, signed }) => (
          <div key={title}>
            <dt className="text-xs text-muted">{title}</dt>
            <dd className="text-sm font-medium whitespace-nowrap tabular-nums sm:text-lg">{signed ? <Pnl value={value}>{formatUsdt(value)}</Pnl> : formatUsdt(value)}</dd>
          </div>
        ))}
      </dl>
      {/* A sum of only some rows must not look like the sum of everything. */}
      <p className="text-xs text-muted sm:ml-auto">{more ? `Sum of the newest ${String(count)}` : 'Sum of everything'}</p>
    </div>
  )
}

function Loading() {
  return (
    <div className="space-y-3 py-2">
      <p className="sr-only">Loading…</p>
      {[1, 2, 3, 4, 5].map((n) => (
        <Placeholder key={n} className="h-8" />
      ))}
    </div>
  )
}

function Empty({ text, good, symbol, onShowAll }: { text: string; good: boolean; symbol: string; onShowAll: () => void }) {
  return (
    <div className="mx-auto max-w-md space-y-4 py-10 text-center text-balance">
      <p className="font-medium">{symbol ? `Nothing here for ${symbol}.` : text}</p>
      {symbol && (
        <button type="button" className="rounded-md bg-line px-4 py-1.5 text-sm font-medium hover:bg-slate-600" onClick={onShowAll}>
          Show all markets
        </button>
      )}
      {!symbol && !good && (
        <Link to="/trade" className="inline-block rounded-md bg-accent px-4 py-1.5 text-sm font-medium text-black">
          Start trading
        </Link>
      )}
    </div>
  )
}

function byDay<T extends Row>(rows: T[]): [string, T[]][] {
  const days = new Map<string, T[]>()
  for (const row of rows) {
    const day = formatDay(row.created_at)
    const list = days.get(day)
    if (list) list.push(row)
    else days.set(day, [row])
  }
  return [...days]
}

/**
 * A table on a wide screen. On a narrow one, every row becomes a block in which
 * each value has its title above it, so nobody has to scroll sideways. That
 * takes away what makes it a table for a screen reader, so the roles say it.
 */
function Days<T extends Row>({ rows, columns, timeTitle }: { rows: T[]; columns: Column<T>[]; timeTitle: string }) {
  return (
    <div className="lg:overflow-x-auto">
      <table role="table" className="w-full text-sm tabular-nums max-lg:block lg:text-xs xl:text-sm">
        <thead role="rowgroup" className="text-xs text-muted max-lg:sr-only">
          <tr role="row">
            <Header>{timeTitle}</Header>
            <Header>Market</Header>
            {columns.map((c) => (
              <Header key={c.title} number={c.number} text={c.text}>
                {c.title}
              </Header>
            ))}
          </tr>
        </thead>
        {byDay(rows).map(([day, list]) => (
          <tbody key={day} role="rowgroup" className="max-lg:block max-lg:[&:nth-child(2)_th]:pt-0">
            <tr role="row" className="max-lg:block">
              <th
                role="rowheader"
                scope="rowgroup"
                colSpan={columns.length + 2}
                className="border-b border-line pt-4 pb-2 text-left text-xs font-medium text-muted max-lg:block"
              >
                {day}
              </th>
            </tr>
            {list.map((row) => (
              <tr
                key={row.id}
                role="row"
                className="border-b border-line last:border-0 hover:bg-line/30 max-lg:grid max-lg:grid-cols-2 max-lg:gap-x-4 max-lg:gap-y-2 max-lg:py-3 sm:max-lg:grid-cols-4"
              >
                <Cell title={timeTitle}>
                  <time dateTime={row.created_at} title={formatTime(row.created_at)} className="text-muted">
                    {formatClock(row.created_at)}
                  </time>
                </Cell>
                <Cell title="Market">
                  <Link to={`/trade/${row.symbol}`} className="font-medium hover:text-accent hover:underline">
                    {row.symbol}
                  </Link>
                </Cell>
                {columns.map((c) => (
                  <Cell key={c.title} title={c.title} number={c.number} text={c.text}>
                    {c.cell(row)}
                  </Cell>
                ))}
              </tr>
            ))}
          </tbody>
        ))}
      </table>
    </div>
  )
}

function Header({ number = false, text = false, children }: { number?: boolean; text?: boolean; children: string }) {
  return (
    <th role="columnheader" scope="col" className={`pr-3 font-normal whitespace-nowrap last:pr-0 xl:pr-4 ${number ? 'text-right' : 'text-left'} ${text ? 'pl-6' : ''}`}>
      {children}
    </th>
  )
}

function Cell({ title, number = false, text = false, children }: { title: string; number?: boolean; text?: boolean; children: ReactNode }) {
  return (
    <td
      role="cell"
      data-title={title}
      // The text after the slash is for screen readers. They already know the title from the header.
      className={`min-w-0 max-lg:before:block max-lg:before:text-xs max-lg:before:text-muted max-lg:before:content-[attr(data-title)_/_''] lg:py-2.5 lg:pr-3 lg:last:pr-0 xl:pr-4 ${number ? 'lg:text-right' : ''} ${text ? 'max-lg:col-span-full lg:pl-6' : 'lg:whitespace-nowrap'}`}
    >
      {children}
    </td>
  )
}
