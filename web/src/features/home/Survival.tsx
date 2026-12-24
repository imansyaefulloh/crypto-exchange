import { useState } from 'react'
import { Slider } from '../../components/Slider'
import { formatDecimal } from '../../lib/format'
import { useMarkets, type Market, type Side } from '../trade/api'
import { lastDay, useCandles, type Candle } from '../trade/candles'
import { DayChart } from './DayChart'
import { duration, replay } from './replay'

const MARGIN = 100

/** Replays the last 24 hours with a position of the visitor's choice. It shows what leverage does before they try it. */
export function Survival() {
  const market = useMarkets().data?.[0]
  return market && <Day market={market} />
}

function Day({ market }: { market: Market }) {
  const candles = lastDay(useCandles(market.symbol, '15m').candles)
  if (candles.length < 2 || !market.last_price) return null
  return <Replay market={market} candles={candles} />
}

function Replay({ market, candles }: { market: Market; candles: Candle[] }) {
  const [side, setSide] = useState<Side>('buy')
  const [leverage, setLeverage] = useState(market.default_leverage)
  const result = replay({ candles, last: market.last_price, side, leverage, maintenanceRate: market.maintenance_rate })
  if (!result) return null
  const { entry, liquidation, end, minutes, change } = result
  const max = market.max_leverage
  const money = formatDecimal((MARGIN * (1 + change)).toFixed(2), 2)
  const price = (value: number) => formatDecimal(value.toFixed(market.price_decimals), market.price_decimals)
  const coin = market.symbol.replace('USDT-PERP', '')

  return (
    <section aria-label="Would you have survived today?">
      <h2 className="text-3xl font-semibold tracking-tight text-balance sm:text-4xl">Would you have survived today?</h2>
      <p className="mt-3 max-w-2xl text-lg text-pretty text-muted">
        Put {MARGIN} USDT on {coin} at the start of the last 24 hours. Choose a direction and a leverage, and see how it ends.
      </p>
      <div className="mt-8 grid overflow-hidden rounded-lg border border-line bg-panel lg:grid-cols-[24rem_1fr]">
        <div className="flex flex-col gap-7 p-4 sm:p-6">
          <fieldset className="grid grid-cols-2 gap-1 rounded-md bg-surface p-1 text-center font-semibold">
            <legend className="sr-only">Direction</legend>
            {(['buy', 'sell'] as const).map((s) => (
              <label
                key={s}
                className={`relative rounded py-2 outline-accent has-focus-visible:outline-2 ${side !== s ? 'text-muted hover:text-slate-100' : s === 'buy' ? 'bg-buy text-black' : 'bg-sell text-black'}`}
              >
                <input
                  type="radio"
                  name="replay-side"
                  className="absolute inset-0 cursor-pointer opacity-0"
                  checked={side === s}
                  onChange={() => {
                    setSide(s)
                  }}
                />
                {s === 'buy' ? 'Long' : 'Short'}
              </label>
            ))}
          </fieldset>
          <div>
            <p aria-hidden="true" className="mb-6 flex items-baseline justify-between">
              <span className="text-muted">Leverage</span>
              <span className="text-2xl font-semibold tabular-nums">{leverage}x</span>
            </p>
            <Slider
              aria-label="Leverage"
              min={1}
              max={max}
              marks={[1, ...[1, 2, 3, 4, 5].map((n) => Math.round((n * max) / 5))]}
              unit="x"
              numbered
              value={leverage}
              onChange={setLeverage}
            />
          </div>
          {/* Its height stays the same for both endings, so the slider never moves away from the hand. */}
          <div className="mt-auto min-h-36 border-t border-line pt-5">
            {/* Without the amount, which changes all the time, a screen reader only announces a new ending. */}
            <p role="status" className={`font-medium ${end === null ? 'text-slate-100' : 'text-sell'}`}>
              {minutes === null ? 'Still open after 24 hours' : `Liquidated within ${duration(minutes)}`}
            </p>
            {end === null ? (
              <>
                <p className={`mt-1 text-4xl font-semibold tracking-tight tabular-nums ${change > 0 ? 'text-buy' : change < 0 ? 'text-sell' : ''}`}>{money} USDT</p>
                <p className="mt-2 text-sm text-muted">What your {MARGIN} USDT would be worth now, before fees and funding.</p>
              </>
            ) : (
              <>
                <p className="mt-1 text-4xl font-semibold tracking-tight">Game over</p>
                <p className="mt-2 text-sm text-muted">
                  Little or nothing of your {MARGIN} USDT is left, wherever the price went afterwards.
                </p>
              </>
            )}
          </div>
        </div>
        <DayChart candles={candles} room={0.3} className="min-h-80 border-line max-lg:border-t lg:min-h-112 lg:border-l">
          {(top) => (
            <>
              {end !== null && (
                <div aria-hidden="true" className="absolute inset-y-0 right-0 bg-panel/70" style={{ left: `${((100 * (end + 1)) / candles.length).toFixed(2)}%` }} />
              )}
              <PriceLevel top={top(entry)} className="border-slate-400 text-slate-100">
                Entry {price(entry)}
              </PriceLevel>
              <PriceLevel top={top(liquidation)} right className="border-sell text-sell">
                Liquidation {price(liquidation)}
              </PriceLevel>
            </>
          )}
        </DayChart>
      </div>
    </section>
  )
}

/** A line across the chart. When its price is outside, its label waits at the edge. */
function PriceLevel({ top, right = false, className, children }: { top: number; right?: boolean; className: string; children: string[] }) {
  const outside = top < 0 || top > 100
  const place = Math.min(100, Math.max(0, top))
  // Near the top, there is no room for the label above its line.
  const below = place < 10
  return (
    <div
      className={`absolute inset-x-0 border-t motion-safe:transition-[top] motion-safe:duration-150 ${className} ${outside ? 'border-transparent' : ''}`}
      style={{ top: `${place.toFixed(2)}%` }}
    >
      <p className={`absolute rounded bg-panel px-2 py-0.5 text-xs font-medium tabular-nums ${right ? 'right-2' : 'left-2'} ${below ? 'top-1' : 'bottom-1'}`}>
        {children} {outside && (top > 100 ? '↓' : '↑')}
      </p>
    </div>
  )
}
