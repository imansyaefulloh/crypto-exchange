import { useEffect, useState, type ReactNode } from 'react'
import { sumDecimals } from '../../lib/decimal'
import { formatDecimal } from '../../lib/format'
import type { Market } from './api'
import type { DaySummary } from './candles'
import { countdown, percent, whoPays } from './funding'

export function MarketHeader({ market, day = null, children }: { market: Market; day?: DaySummary; children?: ReactNode }) {
  const price = (value: string | null | undefined) => (value ? formatDecimal(value, market.price_decimals) : '–')
  const change = day && market.last_price ? sumDecimals([market.last_price, `-${day.open}`]) : null
  const color = !change || Number(change) === 0 ? '' : change.startsWith('-') ? 'text-sell' : 'text-buy'
  const plus = color === 'text-buy' ? '+' : ''
  return (
    <section aria-label="Market prices" className="flex flex-wrap items-center gap-x-6 gap-y-2 rounded bg-panel px-4 py-2 text-xs">
      {children}
      <dl className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <div>
          <dt className="sr-only">Last price</dt>
          <dd className={`text-xl leading-6 font-semibold tabular-nums ${color}`}>{price(market.last_price)}</dd>
          {day && change && (
            <dd className={`tabular-nums ${color}`}>
              <span className="sr-only">Change in 24 hours </span>
              <span>{`${plus}${price(change)} (${plus}${((100 * Number(change)) / Number(day.open)).toFixed(2)}%)`}</span>
            </dd>
          )}
        </div>
        <Item label="Mark">{price(market.mark_price)}</Item>
        <Item label="Index">{price(market.index_price)}</Item>
        <Item label="Expected funding" note={whoPays(market.funding_rate)}>
          {percent(market.funding_rate)}
        </Item>
        {market.next_funding_at && (
          <Item label="Next funding in">
            <Countdown until={market.next_funding_at} />
          </Item>
        )}
        <Item label="24h high">{price(day?.high)}</Item>
        <Item label="24h low">{price(day?.low)}</Item>
        <Item label={`24h volume (${market.symbol.replace('USDT-PERP', '')})`}>
          {day ? formatDecimal(day.volume, market.quantity_decimals) : '–'}
        </Item>
      </dl>
      {/* When it opens, it moves to a line of its own. */}
      <details className="text-muted open:basis-full">
        <summary className="cursor-pointer leading-6">What is funding?</summary>
        <p className="mt-1 max-w-3xl">
          Everyone who has a position at that moment pays or receives this part of its value. When the price here is
          above the index price, longs usually pay shorts, and below it, shorts pay longs. This keeps both prices close
          together. The payment changes the margin of your position, and with it the liquidation price.
        </p>
      </details>
    </section>
  )
}

function Item({ label, note, children }: { label: string; note?: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-muted">{label}</dt>
      <dd className="leading-5 tabular-nums">
        <span>{children}</span>
        {note && <span className="ml-1.5 text-muted">{note}</span>}
      </dd>
    </div>
  )
}

function Countdown({ until }: { until: string }) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = setInterval(() => {
      setNow(Date.now())
    }, 1000)
    return () => {
      clearInterval(timer)
    }
  }, [])
  return countdown(new Date(until).getTime() - now)
}
