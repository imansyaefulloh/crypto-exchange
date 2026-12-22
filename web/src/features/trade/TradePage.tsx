import { useState } from 'react'
import { NavLink, useParams } from 'react-router'
import { ErrorMessage, FormPage } from '../../components/form'
import { formatDecimal } from '../../lib/format'
import { useSession } from '../auth/useSession'
import { useMarkets, useRecentOrders, type Market, type NewOrder } from './api'
import { OpenOrders } from './OpenOrders'
import { OrderBook } from './OrderBook'
import { OrderForm } from './OrderForm'
import { Positions } from './Positions'
import { explainReason } from './reasons'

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
  const session = useSession()
  const [price, setPrice] = useState('')
  const [placed, setPlaced] = useState<(NewOrder & { id: string }) | null>(null)
  // The answer to a new order comes from the engine a moment later.
  const recent = useRecentOrders(market.symbol, placed !== null)
  const result = placed && recent.data?.items.find((o) => o.id === placed.id)
  const pending = result ? null : placed

  return (
    <>
      <dl className="flex gap-6 text-sm">
        <Price label="Mark price" value={market.mark_price} market={market} />
        <Price label="Index price" value={market.index_price} market={market} />
      </dl>
      {result?.status === 'rejected' && <ErrorMessage error={`Order rejected. ${explainReason(result.reason)}`} />}
      <div className="grid gap-4 md:grid-cols-2">
        <OrderBook market={market} onPick={setPrice} />
        <OrderForm market={market} price={price} onPrice={setPrice} onPlaced={setPlaced} />
      </div>
      {session.data && <Positions />}
      {session.data && <OpenOrders market={market} pending={pending} />}
    </>
  )
}

function Price({ label, value, market }: { label: string; value: string; market: Market }) {
  return (
    <div>
      <dt className="text-muted">{label}</dt>
      <dd className="text-lg tabular-nums">{formatDecimal(value, market.price_decimals)}</dd>
    </div>
  )
}
