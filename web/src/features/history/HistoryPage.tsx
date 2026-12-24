import { useEffect, useRef } from 'react'
import { NavLink, Navigate, useParams, useSearchParams } from 'react-router'
import { PageTitle } from '../../components/PageTitle'
import { PagedTable } from '../../components/table'
import { sumDecimals } from '../../lib/decimal'
import { formatTime } from '../../lib/format'
import { useMarkets } from '../trade/api'
import { useFillHistory, useFundingHistory, useLiquidationHistory, useOrderHistory, useTriggerHistory } from './api'
import type { Fill, FundingPayment, Liquidation } from './api'
import { fillColumns, fundingColumns, liquidationColumns, orderColumns, triggerColumns, type Column } from './columns'
import { HistoryList, type Total } from './HistoryList'

const NO_ORDERS = "You haven't placed any orders yet."
const NO_FILLS = 'None of your orders has been filled yet.'
const NO_FUNDING = 'You have no funding payments yet. They happen every 8 hours while you have a position.'

interface ListProps {
  symbol: string
  onShowAll: () => void
}

const LISTS = {
  orders: {
    title: 'Orders',
    about: 'Every order you placed, and what became of it.',
    List: (props: ListProps) => (
      <HistoryList {...props} query={useOrderHistory(props.symbol)} columns={orderColumns} empty={NO_ORDERS} />
    ),
  },
  triggers: {
    title: 'Take-profit and stop-loss',
    about: 'The prices at which a position should close by itself, and whether they did it.',
    List: (props: ListProps) => (
      <HistoryList
        {...props}
        query={useTriggerHistory(props.symbol)}
        columns={[...triggerColumns, { title: 'Last change', cell: (t) => formatTime(t.updated_at) }]}
        timeTitle="Set at"
        empty="You haven't set a take-profit or stop-loss yet."
      />
    ),
  },
  fills: {
    title: 'Fills',
    about: 'Every trade that filled an order of yours. One order can have several.',
    List: (props: ListProps) => (
      <HistoryList {...props} query={useFillHistory(props.symbol)} columns={fillColumns} empty={NO_FILLS} totals={fillTotals} />
    ),
  },
  funding: {
    title: 'Funding',
    about: 'What you paid to the other side of the market, or received from it, while you had a position.',
    List: (props: ListProps) => (
      <HistoryList {...props} query={useFundingHistory(props.symbol)} columns={fundingColumns} empty={NO_FUNDING} totals={fundingTotals} />
    ),
  },
  liquidations: {
    title: 'Liquidations',
    about: 'Positions that the exchange closed because their margin was nearly used up, and where that margin went.',
    List: (props: ListProps) => (
      <HistoryList
        {...props}
        query={useLiquidationHistory(props.symbol)}
        columns={liquidationColumns}
        empty="None of your positions has been liquidated."
        goodWhenEmpty
        totals={liquidationTotals}
      />
    ),
  },
}

const minus = (value: string) => (value.startsWith('-') ? value.slice(1) : `-${value}`)

function fillTotals(fills: Fill[]): Total[] {
  const profit = sumDecimals(fills.map((f) => f.realized_pnl))
  const fees = sumDecimals(fills.map((f) => f.fee))
  return [
    { title: 'Realized PnL', value: profit, signed: true },
    { title: 'Fees', value: fees },
    { title: 'After fees', value: sumDecimals([profit, minus(fees)]), signed: true },
  ]
}

function fundingTotals(payments: FundingPayment[]): Total[] {
  const amounts = payments.map((p) => p.amount)
  return [
    { title: 'Received', value: sumDecimals(amounts.filter((a) => !a.startsWith('-'))) },
    { title: 'Paid', value: sumDecimals(amounts.filter((a) => a.startsWith('-')).map(minus)) },
    { title: 'Together', value: sumDecimals(amounts), signed: true },
  ]
}

function liquidationTotals(liquidations: Liquidation[]): Total[] {
  return [
    { title: 'Loss', value: sumDecimals(liquidations.map((l) => l.realized_pnl)), signed: true },
    { title: 'Fees', value: sumDecimals(liquidations.map((l) => l.fee)) },
    { title: 'Returned', value: sumDecimals(liquidations.map((l) => l.returned)) },
  ]
}

export function HistoryPage() {
  const { list = '' } = useParams()
  const [search, setSearch] = useSearchParams()
  const markets = useMarkets().data
  const nav = useRef<HTMLElement>(null)
  // On a phone, not every title fits. The chosen one has to be visible.
  useEffect(() => {
    const chosen = nav.current?.querySelector<HTMLElement>('[aria-current]')
    if (nav.current && chosen) nav.current.scrollLeft = chosen.offsetLeft - (nav.current.clientWidth - chosen.offsetWidth) / 2
  }, [list])
  if (!Object.hasOwn(LISTS, list)) return <Navigate to="/history/orders" replace />
  const { title, about, List } = LISTS[list as keyof typeof LISTS]

  const wanted = search.get('market') ?? ''
  const symbol = !markets || markets.some((m) => m.symbol === wanted) ? wanted : ''
  const choose = (market: string) => {
    setSearch(market ? { market } : {}, { replace: true })
  }
  return (
    <div className="mx-auto mt-6 max-w-6xl space-y-4">
      <PageTitle tab={title}>History</PageTitle>
      <nav ref={nav} aria-label="History" className="relative flex gap-x-6 overflow-x-auto border-b border-line text-sm [scrollbar-width:none]">
        {Object.entries(LISTS).map(([name, { title }]) => (
          <NavLink
            key={name}
            to={{ pathname: `/history/${name}`, search: symbol && `?market=${symbol}` }}
            className={({ isActive }) =>
              `shrink-0 border-b-2 py-2.5 -outline-offset-2 ${isActive ? 'border-accent font-semibold' : 'border-transparent text-muted hover:text-slate-100'}`
            }
          >
            {title}
          </NavLink>
        ))}
      </nav>
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
        <p className="text-sm text-muted">{about}</p>
        {markets && (
          <div role="group" aria-label="Market" className="flex flex-wrap gap-1 rounded-md bg-panel p-1 text-xs font-medium">
            {['', ...markets.map((m) => m.symbol)].map((market) => (
              <button
                key={market}
                type="button"
                aria-pressed={market === symbol}
                className={`rounded px-1.5 py-1 whitespace-nowrap sm:px-3 ${market === symbol ? 'bg-line' : 'text-muted hover:text-slate-100'}`}
                onClick={() => {
                  choose(market)
                }}
              >
                {market || 'All markets'}
              </button>
            ))}
          </div>
        )}
      </div>
      {/* The key starts every list from its own beginning. */}
      <List
        key={list}
        symbol={symbol}
        onShowAll={() => {
          choose('')
        }}
      />
    </div>
  )
}

type PagedQuery<T> = Parameters<typeof PagedTable>[0]['query'] & { data?: { pages: { items: T[] }[] } }

/** The same lists in the small panel below the chart, where every row has to be short. */
function Compact<T extends { id: string; symbol: string; created_at: string }>(props: { query: PagedQuery<T>; columns: Column<T>[]; empty: string }) {
  const { query, columns, empty } = props
  return (
    <PagedTable
      query={query}
      empty={empty}
      columns={['Time', 'Market', ...columns.map((c) => c.title)]}
      rows={(query.data?.pages.flatMap((page) => page.items) ?? []).map((row) => (
        <tr key={row.id}>
          <td>{formatTime(row.created_at)}</td>
          <td>{row.symbol}</td>
          {columns.map((c) => (
            <td key={c.title} className={c.text ? 'whitespace-normal' : ''}>
              {c.cell(row)}
            </td>
          ))}
        </tr>
      ))}
    />
  )
}

export const Orders = () => <Compact query={useOrderHistory()} columns={orderColumns} empty={NO_ORDERS} />
export const Fills = () => <Compact query={useFillHistory()} columns={fillColumns} empty={NO_FILLS} />
export const Funding = () => <Compact query={useFundingHistory()} columns={fundingColumns} empty={NO_FUNDING} />
