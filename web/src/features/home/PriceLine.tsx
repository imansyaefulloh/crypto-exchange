import type { Candle } from '../trade/candles'

/** The closing prices as a simple line. The numbers next to it say the same. */
export function PriceLine({ candles, area = false, className = '' }: { candles: Candle[]; area?: boolean; className?: string }) {
  const prices = candles.map((c) => Number(c.close))
  const [first, last] = [prices[0], prices.at(-1)]
  if (first === undefined || last === undefined || prices.length < 2) return <div className={className} />
  const low = Math.min(...prices)
  const range = Math.max(...prices) - low || 1
  const points = prices.map((p, i) => `${((100 * i) / (prices.length - 1)).toFixed(2)},${(96 - (92 * (p - low)) / range).toFixed(2)}`)
  const color = last < first ? 'text-sell' : 'text-buy'
  return (
    <svg aria-hidden="true" viewBox="0 0 100 100" preserveAspectRatio="none" className={`${color} ${className}`}>
      {area && <polygon points={`0,100 ${points.join(' ')} 100,100`} fill="currentColor" opacity="0.12" />}
      <polyline points={points.join(' ')} fill="none" stroke="currentColor" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
    </svg>
  )
}
