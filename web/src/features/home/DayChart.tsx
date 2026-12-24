import type { ReactNode } from 'react'
import type { Candle } from '../trade/candles'

interface Props {
  candles: Candle[]
  /** How much room to leave above and below the prices, as a part of their range. */
  room: number
  className?: string
  /** Draws on top of the candles. It gets the height of a price, in percent from the top. */
  children?: (top: (price: number) => number) => ReactNode
}

/** The candles of one day as a picture. The numbers next to it say the same. */
export function DayChart({ candles, room, className = '', children }: Props) {
  const low = Math.min(...candles.map((c) => Number(c.low)))
  const high = Math.max(...candles.map((c) => Number(c.high)))
  const range = high - low || 1
  const top = (price: number) => (100 * (high + room * range - price)) / (range * (1 + 2 * room))
  const step = 100 / candles.length

  // Two paths for each color are much less work for the browser than hundreds of elements.
  const draw = (rising: boolean) => {
    let [wicks, bodies] = ['', '']
    candles.forEach((c, i) => {
      const [open, close] = [Number(c.open), Number(c.close)]
      if (close >= open !== rising) return
      const n = (value: number) => value.toFixed(2)
      wicks += `M${n((i + 0.5) * step)} ${n(top(Number(c.high)))}V${n(top(Number(c.low)))}`
      bodies += `M${n((i + 0.2) * step)} ${n(top(Math.max(open, close)))}h${n(0.6 * step)}V${n(Math.max(top(Math.min(open, close)), top(Math.max(open, close)) + 0.4))}h${n(-0.6 * step)}z`
    })
    return (
      <g className={rising ? 'fill-buy stroke-buy' : 'fill-sell stroke-sell'}>
        <path d={wicks} fill="none" strokeWidth="1" vectorEffect="non-scaling-stroke" />
        <path d={bodies} stroke="none" />
      </g>
    )
  }

  return (
    <div className={`relative overflow-hidden ${className}`}>
      <svg aria-hidden="true" viewBox="0 0 100 100" preserveAspectRatio="none" className="absolute inset-0 size-full">
        {[20, 40, 60, 80].map((y) => (
          <path key={y} d={`M0 ${String(y)}H100`} className="stroke-line/60" strokeWidth="1" vectorEffect="non-scaling-stroke" />
        ))}
        {draw(true)}
        {draw(false)}
      </svg>
      {children?.(top)}
    </div>
  )
}
