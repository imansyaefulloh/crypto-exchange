import { useState, type ReactNode } from 'react'
import { NavLink, useParams } from 'react-router'
import { ErrorMessage, FormPage } from '../../components/form'
import { PageTitle } from '../../components/PageTitle'
import { Tabs } from '../../components/Tabs'
import { formatDecimal } from '../../lib/format'
import { useStoredFlag } from '../../lib/useStored'
import { useSession } from '../auth/useSession'
import { Fills, Funding, Orders } from '../history/HistoryPage'
import { MoveMarket } from '../scenarios/MoveMarket'
import { useBalance } from '../wallet/api'
import { useMarkets, useOpenOrders, usePlacedOrder, type Market, type Order, type PlacedOrder } from './api'
import { AccountPanel } from './AccountPanel'
import { useDay } from './candles'
import { ChartPanel } from './ChartPanel'
import { MarketHeader } from './MarketHeader'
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
    <div data-fill className="-mx-3 mt-1 flex grow flex-col gap-1">
      {/* The key starts every market with an empty form. */}
      <Market key={market.symbol} market={market}>
        <nav aria-label="Markets" className="flex items-baseline gap-4">
        {markets.data.map((m) => (
          <NavLink
            key={m.symbol}
            to={`/trade/${m.symbol}`}
            className={({ isActive }) => (isActive ? 'text-lg font-semibold' : 'text-sm text-muted')}
          >
            {m.symbol}
          </NavLink>
        ))}
        </nav>
      </Market>
    </div>
  )
}

function Market({ market, children }: { market: Market; children: ReactNode }) {
  useLiveMarket(market.symbol)
  const stale = useIsStale()
  const session = useSession()
  const day = useDay(market.symbol)
  const [accountHidden, setAccountHidden] = useStoredFlag('account-hidden')
  const [prices, setPrices] = useState(() => {
    const now = market.last_price ?? market.mark_price
    return { buy: now, sell: now }
  })
  const [placed, setPlaced] = useState<PlacedOrder | null>(null)
  // The answer to a new order comes from the engine a moment later.
  const result = usePlacedOrder(placed)
  const pending = !result && placed?.symbol === market.symbol ? placed : null

  return (
    <>
      <PageTitle className="sr-only" tab={market.symbol}>{`Trade ${market.symbol}`}</PageTitle>
      {stale && (
        <p role="status" className="rounded-md border border-accent p-3 text-sm">
          Live updates are interrupted, so everything here may be old. Reconnecting…
        </p>
      )}
      <MarketHeader market={market} day={day} action={<MoveMarket />}>
        {children}
      </MarketHeader>
      {/* On a wide screen, all of it is visible at once. The chart row gets 65% of
          the height, unless the window is too low for the order form. The 8.3rem
          are everything above the grid, and the gaps. */}
      <div
        className={`grid grow gap-1 md:grid-cols-2 ${accountHidden ? 'xl:grid-cols-[1.75rem_minmax(0,1fr)_calc(17rem+var(--extra))_calc(18rem+var(--extra))]' : 'xl:grid-cols-[14rem_minmax(0,1fr)_calc(17rem+var(--extra))_calc(18rem+var(--extra))]'} ${session.data ? 'xl:grid-rows-[minmax(22rem,1fr)_max(17rem,calc((100dvh-8.55rem)*0.35))]' : 'xl:grid-rows-[minmax(22rem,1fr)_auto]'}`}
      >
        <div className="grid min-w-0 md:col-span-2">
          <ChartPanel market={market} onPlaced={setPlaced} />
        </div>
        <OrderBook market={market} onPick={(price) => { setPrices({ buy: price, sell: price }) }} />
        <RecentTrades market={market} />
        <div className="flex flex-col gap-1 md:col-span-2 xl:col-start-3 xl:row-start-2">
          {result && <Outcome order={result} />}
          <OrderForm market={market} prices={prices} onPrices={setPrices} onPlaced={setPlaced} />
        </div>
        {session.data ? (
          <>
            <div className="grid min-w-0 md:col-span-2 xl:col-span-1 xl:col-start-2 xl:row-start-2">
              <Lists market={market} pending={pending} onPlaced={setPlaced} />
            </div>
            <div className="grid md:col-span-2 xl:col-span-1 xl:col-start-1 xl:row-start-2">
              <AccountPanel hidden={accountHidden} onToggle={() => { setAccountHidden(!accountHidden) }} />
            </div>
          </>
        ) : (
          <p className="rounded bg-panel p-4 text-sm text-muted md:col-span-2 xl:row-start-2">
            Your positions and orders appear here after you log in.
          </p>
        )}
      </div>
    </>
  )
}

function Lists({ market, pending, onPlaced }: { market: Market; pending: PlacedOrder | null; onPlaced: (order: PlacedOrder) => void }) {
  const positions = useBalance().data?.positions.length ?? 0
  const orders = useOpenOrders(market.symbol).orders.length
  return (
    <Tabs
      label="Your trading"
      tabs={[
        { name: 'positions', title: `Positions (${String(positions)})`, content: <Positions onPlaced={onPlaced} />, keep: true },
        { name: 'open', title: `Open orders (${String(orders)})`, content: <OpenOrders market={market} pending={pending} />, keep: true },
        { name: 'orders', title: 'Order history', content: <Orders /> },
        { name: 'fills', title: 'Trade history', content: <Fills /> },
        { name: 'funding', title: 'Funding history', content: <Funding /> },
      ]}
    />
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
    <p role="status" className="rounded bg-panel p-3 text-sm">
      Your order was filled.
    </p>
  )
}
