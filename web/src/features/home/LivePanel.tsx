import { Link } from 'react-router'
import { formatDecimal } from '../../lib/format'
import { useBook, useMarkets, type Market } from '../trade/api'
import { changeOfDay, lastDay, summarizeDay, useCandles } from '../trade/candles'
import { PriceLine } from './PriceLine'

const LEVELS = 5

/** The first market as it is right now: its price, its day, and its best orders. */
export function LivePanel() {
  const market = useMarkets().data?.[0]
  // It keeps its place while the market loads, so nothing jumps.
  return <div className="min-h-104 rounded-lg bg-panel">{market && <Panel market={market} />}</div>
}

function Panel({ market }: { market: Market }) {
  const { candles } = useCandles(market.symbol, '15m')
  const book = useBook(market.symbol).data
  const day = summarizeDay(candles)
  const change = changeOfDay(market.last_price, day)
  const price = (value: string | null | undefined) => (value ? formatDecimal(value, market.price_decimals) : '–')
  const bids = book?.bids.slice(0, LEVELS) ?? []
  const asks = book?.asks.slice(0, LEVELS) ?? []
  const most = Math.max(...[...bids, ...asks].map(([, quantity]) => Number(quantity)))

  const side = (levels: typeof bids, name: string, color: 'buy' | 'sell') => (
    <table className="w-full table-fixed text-xs tabular-nums">
      <caption className="pb-1 text-left text-muted">{name}</caption>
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
            <tr key={level} className="h-6" style={{ backgroundImage: `linear-gradient(to left, ${shade} ${share}, transparent ${share})` }}>
              <td className={color === 'buy' ? 'text-buy' : 'text-sell'}>{price(level)}</td>
              <td className="pr-1 text-right">{formatDecimal(quantity, market.quantity_decimals)}</td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )

  return (
    <section aria-label={`${market.symbol} now`} className="flex min-h-104 flex-col">
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-2 px-5 pt-4">
        <div>
          <h2 className="text-sm text-muted">{market.symbol}</h2>
          <p className="flex flex-wrap items-baseline gap-x-3 tabular-nums">
            <span className={`text-3xl font-semibold ${change?.color ?? ''}`}>{price(market.last_price)}</span>
            {change && (
              <span>
                <span className={change.color}>{change.percent}</span> <span className="text-sm text-muted">in 24 hours</span>
              </span>
            )}
          </p>
        </div>
        <Link to={`/trade/${market.symbol}`} className="mb-1 text-sm font-medium text-accent hover:underline">
          Open the full chart
        </Link>
      </div>
      <PriceLine area candles={lastDay(candles)} className="mt-4 block h-40 w-full grow" />
      <div className="grid grid-cols-2 gap-5 border-t border-line px-5 py-3">
        {side(bids, 'Buy orders', 'buy')}
        {side(asks, 'Sell orders', 'sell')}
      </div>
    </section>
  )
}
