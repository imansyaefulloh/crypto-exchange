import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { formatDecimal } from '../../lib/format'
import { useBook, useMarkets, type Book, type Market } from '../trade/api'
import { changeOfDay, lastDay, summarizeDay, useCandles } from '../trade/candles'
import { percent } from '../trade/funding'
import { DayChart } from './DayChart'

const LEVELS = 6

/** The first market as it is right now: its price, its day, and its best orders. */
export function LivePanel() {
  const market = useMarkets().data?.[0]
  // It keeps its place while the market loads, so nothing jumps.
  return <div className="min-h-192 rounded-lg border border-line bg-panel lg:min-h-120">{market && <Panel market={market} />}</div>
}

function Panel({ market }: { market: Market }) {
  const { candles } = useCandles(market.symbol, '15m')
  const book = useBook(market.symbol).data
  const day = summarizeDay(candles)
  const shown = lastDay(candles)
  const change = changeOfDay(market.last_price, day)
  const price = (value: string | null | undefined) => (value ? formatDecimal(value, market.price_decimals) : '–')
  const last = market.last_price

  return (
    <section aria-label={`${market.symbol} now`} className="flex min-h-192 flex-col lg:min-h-120">
      <div className="flex flex-wrap items-center justify-between gap-x-10 gap-y-3 border-b border-line px-4 py-4 sm:px-6">
        <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1 tabular-nums">
          <h2 className="font-semibold max-sm:w-full">{market.symbol}</h2>
          <p className={`text-3xl font-semibold tracking-tight ${change?.color ?? ''}`}>{price(last)}</p>
          {change && (
            <p>
              <span className={change.color}>{change.percent}</span> <span className="text-sm text-muted">in 24 hours</span>
            </p>
          )}
        </div>
        <dl className="flex gap-x-8 text-sm tabular-nums max-sm:w-full max-sm:justify-between">
          <Fact name="24h high">{price(day?.high)}</Fact>
          <Fact name="24h low">{price(day?.low)}</Fact>
          <Fact name="Funding">{percent(market.funding_rate)}</Fact>
        </dl>
      </div>
      <div className="grid grow lg:grid-cols-[1fr_20rem]">
        <div className="flex min-h-72 flex-col">
          {shown.length > 1 && (
            <DayChart candles={shown} room={0.08} className="grow">
              {(top) =>
                last && (
                  <div aria-hidden="true" className="absolute inset-x-0 border-t border-dashed border-accent" style={{ top: `${top(Number(last)).toFixed(2)}%` }}>
                    <span className="absolute right-0 -translate-y-1/2 rounded-l bg-accent px-2 py-0.5 text-xs font-semibold text-black tabular-nums">
                      {price(last)}
                    </span>
                  </div>
                )
              }
            </DayChart>
          )}
          <div className="mt-auto flex items-center justify-between border-t border-line px-4 py-3 text-sm sm:px-6">
            <p className="text-muted">Last 24 hours, one candle for every 15 minutes</p>
            <Link to={`/trade/${market.symbol}`} className="shrink-0 pl-4 font-medium text-accent hover:underline">
              Open the full chart
            </Link>
          </div>
        </div>
        <Ladder market={market} book={book} />
      </div>
    </section>
  )
}

function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-xs text-muted">{name}</dt>
      <dd className="font-medium">{children}</dd>
    </div>
  )
}

/** The best orders of both sides. They meet in the middle, where the next trade happens. */
function Ladder({ market, book }: { market: Market; book: Book | undefined }) {
  const bids = book?.bids.slice(0, LEVELS) ?? []
  const asks = book?.asks.slice(0, LEVELS) ?? []
  const most = Math.max(...[...bids, ...asks].map(([, quantity]) => Number(quantity)))
  const coin = market.symbol.replace('USDT-PERP', '')

  const side = (levels: Book['bids'], name: string, color: 'buy' | 'sell') => (
    <table className="w-full table-fixed text-sm tabular-nums">
      <caption className="sr-only">{name}</caption>
      <thead className="sr-only">
        <tr>
          <th>Price</th>
          <th>Size</th>
        </tr>
      </thead>
      <tbody>
        {levels.map(([level, quantity]) => {
          const share = `${((100 * Number(quantity)) / most).toFixed(1)}%`
          const shade = `color-mix(in srgb, var(--color-${color}) 14%, transparent)`
          return (
            <tr key={level} className="h-7" style={{ backgroundImage: `linear-gradient(to left, ${shade} ${share}, transparent ${share})` }}>
              <td className={`pl-4 sm:pl-6 lg:pl-4 ${color === 'buy' ? 'text-buy' : 'text-sell'}`}>{formatDecimal(level, market.price_decimals)}</td>
              <td className="pr-4 text-right sm:pr-6 lg:pr-4">{formatDecimal(quantity, market.quantity_decimals)}</td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )

  return (
    <div className="flex flex-col justify-center border-line py-3 max-lg:border-t lg:border-l">
      <p aria-hidden="true" className="flex justify-between px-4 pb-2 text-xs text-muted sm:px-6 lg:px-4">
        <span>Price (USDT)</span>
        <span>Size ({coin})</span>
      </p>
      {side(asks.toReversed(), 'Sell orders', 'sell')}
      <p className="my-2 flex justify-between border-y border-line px-4 py-2 text-xs text-muted sm:px-6 lg:px-4">
        <span>Sellers above</span>
        <span>Buyers below</span>
      </p>
      {side(bids, 'Buy orders', 'buy')}
    </div>
  )
}
