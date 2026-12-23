import { Link } from 'react-router'
import { ErrorMessage } from '../../components/form'
import { formatDecimal } from '../../lib/format'
import { useMarkets, type Market } from '../trade/api'
import { changeOfDay, lastDay, summarizeDay, useCandles } from '../trade/candles'
import { useLiveMarket } from '../trade/useLive'
import { PriceLine } from './PriceLine'

/** All markets with their last 24 hours. A phone shows only the main columns. */
export function MarketTable() {
  const markets = useMarkets()
  return (
    <section aria-label="Markets">
      <h2 className="mb-4 text-2xl font-semibold">Markets</h2>
      <ErrorMessage error={markets.error?.message} />
      <div className="min-h-44 rounded-lg bg-panel px-4 py-2 sm:px-6">
        {markets.isPending && <p className="py-4 text-muted">Loading…</p>}
        {markets.data && (
          <table className="w-full text-right text-sm tabular-nums">
            <thead className="text-xs text-muted">
              <tr className="*:py-2 *:font-normal">
                <th className="text-left">Market</th>
                <th>Last price</th>
                <th>24h change</th>
                <th className="max-md:hidden">24h high</th>
                <th className="max-md:hidden">24h low</th>
                <th className="max-md:hidden">24h volume</th>
                <th className="max-lg:hidden">Last 24 hours</th>
                <th className="max-sm:hidden">
                  <span className="sr-only">Trade</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {markets.data.map((m) => (
                <Row key={m.symbol} market={m} />
              ))}
            </tbody>
          </table>
        )}
      </div>
    </section>
  )
}

function Row({ market }: { market: Market }) {
  // This also keeps the big panel above the table fresh.
  useLiveMarket(market.symbol)
  const { candles } = useCandles(market.symbol, '15m')
  const day = summarizeDay(candles)
  const change = changeOfDay(market.last_price, day)
  const price = (value: string | null | undefined) => (value ? formatDecimal(value, market.price_decimals) : '–')
  const coin = market.symbol.replace('USDT-PERP', '')
  return (
    <tr className="border-t border-line *:py-4">
      <td className="text-left">
        <Link to={`/trade/${market.symbol}`} className="inline-block hover:text-accent">
          <span className="text-base font-semibold">{coin}USDT</span>{' '}
          <span className="text-xs text-muted max-sm:block">Perpetual</span>
        </Link>
      </td>
      <td className="text-base font-medium">{price(market.last_price)}</td>
      <td className={change?.color}>{change?.percent ?? '–'}</td>
      <td className="max-md:hidden">{price(day?.high)}</td>
      <td className="max-md:hidden">{price(day?.low)}</td>
      <td className="max-md:hidden">{day ? `${formatDecimal(day.volume, market.quantity_decimals)} ${coin}` : '–'}</td>
      <td className="max-lg:hidden">
        <PriceLine candles={lastDay(candles)} className="ml-auto h-9 w-32" />
      </td>
      <td className="max-sm:hidden">
        <Link
          to={`/trade/${market.symbol}`}
          aria-label={`Trade ${market.symbol}`}
          className="rounded bg-line px-4 py-2 font-medium hover:bg-slate-600"
        >
          Trade
        </Link>
      </td>
    </tr>
  )
}
