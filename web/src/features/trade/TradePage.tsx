import { useState } from 'react'
import { NavLink, useParams } from 'react-router'
import { ErrorMessage, FormPage } from '../../components/form'
import { formatDecimal } from '../../lib/format'
import { useSession } from '../auth/useSession'
import { useMarkets, usePlacedOrder, type Market, type Order, type PlacedOrder } from './api'
import { ChartPanel } from './ChartPanel'
import { OpenOrders } from './OpenOrders'
import { OrderBook } from './OrderBook'
import { OrderForm } from './OrderForm'
import { Positions } from './Positions'
import { RecentTrades } from './RecentTrades'
import { explainReason } from './reasons'
import { useIsStale, useLiveMarket } from './useLive'

export function TradePage() {
  const { symbol } = useParams()
  const markets = useMarkets()
  if (!markets.data) {
    return (
      <div className="mt-6">
        <ErrorMessage error={markets.error?.message} />
        {markets.isPending && <p className="text-center text-muted">Loading…</p>}
      </div>
    )
  }
  const market = markets.data.find((m) => m.symbol === symbol)
  if (!market) return <FormPage title="There is no such market">{null}</FormPage>
  return (
    <div className="mx-auto mt-4 max-w-6xl space-y-4">
      <nav aria-label="Markets" className="flex gap-4">
        {markets.data.map((m) => (
          <NavLink
            key={m.symbol}
            to={`/trade/${m.symbol}`}
            className={({ isActive }) => (isActive ? 'font-semibold text-accent' : 'text-muted')}
          >
            {m.symbol}
          </NavLink>
        ))}
      </nav>
      {/* The key starts every market with an empty form. */}
      <Market key={market.symbol} market={market} />
    </div>
  )
}

function Market({ market }: { market: Market }) {
  useLiveMarket(market.symbol)
  const stale = useIsStale()
  const session = useSession()
  const [price, setPrice] = useState('')
  const [placed, setPlaced] = useState<PlacedOrder | null>(null)
  // The answer to a new order comes from the engine a moment later.
  const result = usePlacedOrder(placed)
  const pending = !result && placed?.symbol === market.symbol ? placed : null

  return (
    <>
      {stale && (
        <p role="status" className="rounded-md border border-accent p-3 text-sm">
          Live updates are interrupted, so everything here may be old. Reconnecting…
        </p>
      )}
      <dl className="flex gap-6 text-sm">
        <Price label="Last price" value={market.last_price} market={market} />
        <Price label="Mark price" value={market.mark_price} market={market} />
        <Price label="Index price" value={market.index_price} market={market} />
      </dl>
      <ChartPanel market={market} />
      {result && <Outcome order={result} />}
      <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        <OrderBook market={market} onPick={setPrice} />
        <OrderForm market={market} price={price} onPrice={setPrice} onPlaced={setPlaced} />
        <RecentTrades market={market} />
      </div>
      {session.data && <Positions onPlaced={setPlaced} />}
      {session.data && <OpenOrders market={market} pending={pending} />}
    </>
  )
}

function Outcome({ order }: { order: Order }) {
  if (order.status === 'rejected') return <ErrorMessage error={`Order rejected. ${explainReason(order.reason)}`} />
  if (order.status === 'cancelled' && order.reason !== 'cancelled_by_user') {
    const filled = /[1-9]/.test(order.filled)
    const start = filled ? `Only ${formatDecimal(order.filled, 0)} was filled.` : "Your order wasn't filled."
    return <ErrorMessage error={`${start} ${explainReason(order.reason)}`} />
  }
  if (order.status !== 'filled') return null
  return (
    <p role="status" className="rounded-md border border-line p-3 text-sm">
      Your order was filled.
    </p>
  )
}

function Price({ label, value, market }: { label: string; value: string | null; market: Market }) {
  return (
    <div>
      <dt className="text-muted">{label}</dt>
      <dd className="text-lg tabular-nums">{value ? formatDecimal(value, market.price_decimals) : '–'}</dd>
    </div>
  )
}
