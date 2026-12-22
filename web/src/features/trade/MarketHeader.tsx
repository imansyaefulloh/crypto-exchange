import { useEffect, useState, type ReactNode } from 'react'
import { formatDecimal } from '../../lib/format'
import type { Market } from './api'
import { countdown, percent, whoPays } from './funding'

export function MarketHeader({ market }: { market: Market }) {
  const price = (value: string | null) => (value ? formatDecimal(value, market.price_decimals) : '–')
  return (
    <div className="space-y-2 text-sm">
      <dl className="flex flex-wrap gap-x-6 gap-y-3">
        <Item label="Last price">{price(market.last_price)}</Item>
        <Item label="Mark price">{price(market.mark_price)}</Item>
        <Item label="Index price">{price(market.index_price)}</Item>
        <Item label="Expected funding" note={whoPays(market.funding_rate)}>
          {percent(market.funding_rate)}
        </Item>
        {market.next_funding_at && (
          <Item label="Next funding in">
            <Countdown until={market.next_funding_at} />
          </Item>
        )}
      </dl>
      <details className="text-muted">
        <summary className="cursor-pointer">What is funding?</summary>
        <p className="mt-1 max-w-3xl">
          Everyone who has a position at that moment pays or receives this part of its value. When the price here is
          above the index price, longs usually pay shorts, and below it, shorts pay longs. This keeps both prices close
          together. The payment changes the margin of your position, and with it the liquidation price.
        </p>
      </details>
    </div>
  )
}

function Item({ label, note, children }: { label: string; note?: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-muted">{label}</dt>
      <dd className="text-lg tabular-nums">{children}</dd>
      {note && <dd className="text-xs text-muted">{note}</dd>}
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
