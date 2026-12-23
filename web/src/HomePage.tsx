import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { PageTitle } from './components/PageTitle'
import { Pnl } from './components/table'
import { useSession } from './features/auth/useSession'
import { LivePanel } from './features/home/LivePanel'
import { MarketTable } from './features/home/MarketTable'
import { useMarkets } from './features/trade/api'
import { addUp, useBalance } from './features/wallet/api'
import { fetchReadiness } from './lib/api'
import { formatUsdt } from './lib/format'

const MAIN_BUTTON = 'rounded-md bg-accent px-6 py-3 font-semibold text-black hover:brightness-110'
const SECOND_BUTTON = 'rounded-md bg-line px-6 py-3 font-semibold hover:bg-slate-600'
const SOURCE = 'https://github.com/imansyaefulloh/crypto-exchange'

export function HomePage() {
  const session = useSession()
  return (
    <div className="mx-auto max-w-6xl space-y-16 pt-8 lg:space-y-24 lg:pt-16">
      <div className="grid items-center gap-10 lg:grid-cols-2 lg:gap-16">
        <div>
          <PageTitle className="text-4xl leading-tight font-semibold text-balance sm:text-5xl sm:leading-tight">
            Practice futures trading without risk
          </PageTitle>
          <p className="mt-5 max-w-lg text-lg text-muted">
            Trade Bitcoin and Ether futures with fake money. The order book, the leverage, and the liquidations work like on
            a real exchange.
          </p>
          <div className="mt-8 min-h-28">{!session.isPending && (session.data ? <Money /> : <Invitation />)}</div>
        </div>
        <LivePanel />
      </div>
      <MarketTable />
      {!session.isPending && !session.data && <Steps />}
      <Rules />
      <footer className="flex flex-wrap items-center justify-between gap-x-8 gap-y-3 border-t border-line pt-6 text-sm text-muted">
        <ApiStatus />
        <a href={SOURCE} className="hover:text-slate-100 hover:underline">
          Source code on GitHub
        </a>
      </footer>
    </div>
  )
}

function Invitation() {
  return (
    <div className="flex flex-wrap gap-3">
      <Link to="/register" className={MAIN_BUTTON}>
        Create account
      </Link>
      <Link to="/trade" className={SECOND_BUTTON}>
        Look around first
      </Link>
    </div>
  )
}

/** What a trader wants to know first when they come back. */
function Money() {
  const { data } = useBalance()
  const sums = data && addUp(data)
  return (
    <>
      <dl className="flex flex-wrap gap-x-10 gap-y-3 tabular-nums">
        <div>
          <dt className="text-sm text-muted">Total value</dt>
          <dd className="text-2xl font-semibold">{sums ? formatUsdt(sums.total) : '–'}</dd>
        </div>
        <div>
          <dt className="text-sm text-muted">Unrealized PnL</dt>
          <dd className="text-2xl font-semibold">{sums ? <Pnl value={sums.profit}>{formatUsdt(sums.profit)}</Pnl> : '–'}</dd>
        </div>
      </dl>
      <div className="mt-6 flex flex-wrap gap-3">
        <Link to="/trade" className={MAIN_BUTTON}>
          Trade now
        </Link>
        <Link to="/wallet" className={SECOND_BUTTON}>
          Deposit
        </Link>
      </div>
    </>
  )
}

function Steps() {
  const steps = [
    ['Create an account', 'An email address and a password are enough. We send you a link to confirm the address.'],
    ['Deposit fake money', 'Take up to 10,000 USDT at a time. It costs nothing and arrives at once.'],
    ['Open a position', 'Go long if you expect a higher price, or short if you expect a lower one.'],
  ]
  return (
    <section aria-label="How to start">
      <h2 className="mb-6 text-2xl font-semibold">Start in three steps</h2>
      <ol className="grid gap-8 md:grid-cols-3">
        {steps.map(([title, text], i) => (
          <li key={title} className="flex gap-4">
            <span aria-hidden="true" className="flex size-8 shrink-0 items-center justify-center rounded-full bg-line font-semibold text-accent">
              {i + 1}
            </span>
            <div>
              <h3 className="mt-1 font-semibold">{title}</h3>
              <p className="mt-1 text-muted">{text}</p>
            </div>
          </li>
        ))}
      </ol>
    </section>
  )
}

/** The numbers come from the exchange, so this text can't promise something else. */
function Rules() {
  const market = useMarkets().data?.[0]
  if (!market) return null
  const percent = (fraction: string) => `${String(Number((100 * Number(fraction)).toFixed(4)))}%`
  return (
    <section aria-label="Rules">
      <h2 className="mb-2 text-2xl font-semibold">The rules of a real futures exchange</h2>
      <dl className="grid gap-x-12 md:grid-cols-2">
        <Rule title={`Up to ${String(market.max_leverage)}x leverage`}>
          Every position has its own margin, so one bad trade can&apos;t take the rest of your money.
        </Rule>
        <Rule title={`${percent(market.maker_fee)} maker, ${percent(market.taker_fee)} taker`}>
          You pay less when your order waits in the book than when it fills at once.
        </Rule>
        <Rule title="Funding every 8 hours">
          Longs pay shorts, or the other way round. This keeps the price close to the index.
        </Rule>
        <Rule title={`Liquidation at ${percent(market.maintenance_rate)} margin`}>
          The exchange closes a position when its margin falls below this part of its value.
        </Rule>
        <Rule title="Take-profit and stop-loss">They close your position when the price reaches your limit, even while you are away.</Rule>
        <Rule title="Always someone to trade with">Bots place orders day and night, next to those of other people.</Rule>
      </dl>
    </section>
  )
}

function Rule({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="border-b border-line py-5">
      <dt className="text-lg font-semibold">{title}</dt>
      <dd className="mt-1 text-muted">{children}</dd>
    </div>
  )
}

function ApiStatus() {
  const { data, isPending, isError } = useQuery({
    queryKey: ['readiness'],
    queryFn: ({ signal }) => fetchReadiness(signal),
    refetchInterval: 5000,
    retry: false,
  })

  let text = 'The exchange is running'
  let color = 'bg-buy'
  if (isPending) {
    text = 'Checking the exchange…'
    color = 'bg-muted'
  } else if (isError) {
    text = 'The API cannot be reached'
    color = 'bg-sell'
  } else if (data === 'database-unavailable') {
    text = 'The API is up, but its database is not'
    color = 'bg-accent'
  }

  return (
    <p role="status" className="flex items-center gap-2">
      <span aria-hidden="true" className={`size-2 rounded-full ${color}`} />
      {text}
    </p>
  )
}
