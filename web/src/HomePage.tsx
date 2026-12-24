import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { PageTitle } from './components/PageTitle'
import { Pnl } from './components/table'
import { useSession } from './features/auth/useSession'
import { LivePanel } from './features/home/LivePanel'
import { MarketTable } from './features/home/MarketTable'
import { Survival } from './features/home/Survival'
import { useMarkets } from './features/trade/api'
import { addUp, useBalance } from './features/wallet/api'
import { fetchReadiness } from './lib/api'
import { formatUsdt, toCents } from './lib/format'

const MAIN_BUTTON = 'rounded-md bg-accent px-6 py-3 text-center font-semibold text-black hover:brightness-110'
const SECOND_BUTTON = 'rounded-md bg-line px-6 py-3 text-center font-semibold hover:bg-slate-600'
const HEADING = 'text-3xl font-semibold tracking-tight text-balance sm:text-4xl'
const SOURCE = 'https://github.com/imansyaefulloh/crypto-exchange'

export function HomePage() {
  const session = useSession()
  return (
    <div className="mx-auto max-w-7xl space-y-24 pt-10 lg:space-y-32 lg:pt-16">
      <div className="space-y-10 lg:space-y-14">
        <div className="grid items-end gap-x-16 gap-y-6 lg:grid-cols-[1fr_26rem]">
          <PageTitle
            tab="Practice futures trading without risk"
            className="text-5xl leading-none font-semibold tracking-tighter sm:text-7xl sm:leading-none lg:text-6xl lg:leading-none xl:text-8xl xl:leading-none"
          >
            Make your worst trades here
          </PageTitle>
          <div>
            <p className="text-lg text-pretty text-slate-300">
              A futures exchange with real rules and fake money. Trade Bitcoin and Ether, get liquidated, and try again. It
              costs you nothing.
            </p>
            <div className="mt-6 min-h-12">{!session.isPending && (session.data ? <Money /> : <Invitation />)}</div>
          </div>
        </div>
        <LivePanel />
      </div>
      <MarketTable />
      <Survival />
      <Rules />
      {!session.isPending && !session.data && <Steps />}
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
    <div className="flex flex-wrap gap-3 *:grow sm:*:grow-0">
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
  const profit = toCents(sums?.profit ?? '0')
  return (
    <>
      <dl className="flex flex-wrap gap-x-10 gap-y-3 tabular-nums">
        <div>
          <dt className="text-sm text-muted">Total value</dt>
          <dd className="text-2xl font-semibold">{sums ? formatUsdt(toCents(sums.total)) : '–'}</dd>
        </div>
        <div>
          <dt className="text-sm text-muted">Unrealized PnL</dt>
          <dd className="text-2xl font-semibold">{sums ? <Pnl value={profit}>{formatUsdt(profit)}</Pnl> : '–'}</dd>
        </div>
      </dl>
      <div className="mt-6 flex flex-wrap gap-3 *:grow sm:*:grow-0">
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

/** The last thing on the page, for a visitor who has read all of it. */
function Steps() {
  const steps = [
    ['Create an account', 'An email address and a password are enough. We send you a link to confirm the address.'],
    ['Deposit fake money', 'Take up to 10,000 USDT at a time. It costs nothing and arrives at once.'],
    ['Open a position', 'Go long if you expect a higher price, or short if you expect a lower one.'],
  ]
  return (
    <section aria-label="How to start" className="rounded-lg border border-line bg-panel p-6 sm:p-10">
      <div className="flex flex-wrap items-center justify-between gap-x-10 gap-y-6">
        <h2 className={HEADING}>Your first trade is three steps away</h2>
        <Link to="/register" className={`${MAIN_BUTTON} max-sm:w-full`}>
          Create account
        </Link>
      </div>
      <ol className="mt-10 grid gap-8 md:grid-cols-3">
        {steps.map(([title, text], i) => (
          <li key={title} className="border-t border-slate-600 pt-4">
            <h3 className="text-lg font-semibold">
              <span aria-hidden="true" className="mr-3 text-accent tabular-nums">
                {i + 1}
              </span>
              {title}
            </h3>
            <p className="mt-2 text-pretty text-muted">{text}</p>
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
    <section aria-label="Rules" className="grid gap-x-16 gap-y-8 lg:grid-cols-[1fr_2fr]">
      <div className="self-start lg:sticky lg:top-10">
        <h2 className={HEADING}>Only the money is fake</h2>
        <p className="mt-3 text-lg text-pretty text-muted">The rest follows the rules of a real futures exchange.</p>
      </div>
      <dl className="border-t border-line">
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
    <div className="grid gap-x-8 gap-y-1 border-b border-line py-6 sm:grid-cols-2">
      <dt className="text-lg font-semibold">{title}</dt>
      <dd className="text-pretty text-muted">{children}</dd>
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
