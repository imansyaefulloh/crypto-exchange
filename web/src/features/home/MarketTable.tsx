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
      <h2 className="mb-6 text-3xl font-semibold tracking-tight sm:text-4xl">Markets</h2>
      <ErrorMessage error={markets.error?.message} />
      <div className="min-h-52 overflow-hidden rounded-lg border border-line bg-panel">
        {markets.isPending && <p className="p-4 text-muted sm:px-6">Loading…</p>}
        {markets.data && (
          <table className="w-full text-right text-sm tabular-nums">
            <thead className="text-xs text-muted">
              <tr className="*:px-2 *:py-3 *:font-normal *:first:pl-4 *:last:pr-4 sm:*:first:pl-6 sm:*:last:pr-6">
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
    <tr className="relative border-t border-line *:px-2 *:py-5 *:first:pl-4 *:last:pr-4 hover:bg-line/40 sm:*:first:pl-6 sm:*:last:pr-6">
      <td className="text-left">
        {/* The link covers its whole row, so a click anywhere opens the market. */}
        <Link to={`/trade/${market.symbol}`} className="inline-block after:absolute after:inset-0">
          <span className="text-lg font-semibold">{coin}USDT</span>{' '}
          <span className="text-xs text-muted max-sm:block">Perpetual</span>
        </Link>
      </td>
      <td className="text-lg font-medium">{price(market.last_price)}</td>
      <td className={`text-base ${change?.color ?? ''}`}>{change?.percent ?? '–'}</td>
      <td className="max-md:hidden">{price(day?.high)}</td>
      <td className="max-md:hidden">{price(day?.low)}</td>
      <td className="max-md:hidden">{day ? `${formatDecimal(day.volume, market.quantity_decimals)} ${coin}` : '–'}</td>
      <td className="max-lg:hidden">
        <PriceLine candles={lastDay(candles)} className="ml-auto h-10 w-36" />
      </td>
      <td className="max-sm:hidden">
        <Link
          to={`/trade/${market.symbol}`}
          aria-label={`Trade ${market.symbol}`}
          className="relative rounded-md bg-line px-4 py-2 font-medium hover:bg-slate-600"
        >
          Trade
        </Link>
      </td>
    </tr>
  )
}
