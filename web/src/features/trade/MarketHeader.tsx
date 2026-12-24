import { useEffect, useState, type ReactNode } from 'react'
import { formatDecimal } from '../../lib/format'
import type { Market } from './api'
import { changeOfDay, type DaySummary } from './candles'
import { countdown, percent, whoPays } from './funding'
import { FundingInfo } from './FundingInfo'

export function MarketHeader({ market, day = null, action, children }: { market: Market; day?: DaySummary; action?: ReactNode; children?: ReactNode }) {
  const price = (value: string | null | undefined) => (value ? formatDecimal(value, market.price_decimals) : '–')
  const change = changeOfDay(market.last_price, day)
  const color = change?.color ?? ''
  return (
    <section aria-label="Market prices" className="flex flex-wrap items-center gap-x-6 gap-y-2 rounded bg-panel px-4 py-2 text-xs">
      {children}
      <dl className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <div>
          <dt className="sr-only">Last price</dt>
          <dd className={`text-xl leading-6 font-semibold tabular-nums ${color}`}>{price(market.last_price)}</dd>
          {change && (
            <dd className={`tabular-nums ${color}`}>
              <span className="sr-only">Change in 24 hours </span>
              <span>{`${change.plus}${price(change.amount)} (${change.percent})`}</span>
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
      {/* Side by side, they would need a second row on a small desktop. The negative
          margin uses the padding, so that the header doesn't become higher. */}
      <div className="flex flex-wrap items-center gap-x-6 gap-y-1 xl:-my-1 xl:flex-col xl:items-start xl:gap-0">
        <FundingInfo market={market} countdown={market.next_funding_at ? <Countdown until={market.next_funding_at} /> : '–'} />
        {action}
      </div>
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
