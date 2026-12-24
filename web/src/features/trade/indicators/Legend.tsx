import { useMemo } from 'react'
import type { PriceBar } from '../priceBars'
import { calculate, INDICATORS, isOwnChart, textOf, titleOf, type Decimals, type Indicator } from './catalog'
import { IndicatorActions } from './IndicatorActions'

interface Props {
  indicators: Indicator[]
  onChange: (indicators: Indicator[]) => void
  bars: PriceBar[]
  /** The bar whose values are shown. */
  at: number
  decimals: Decimals
  /** Where the chart of each pane begins, in pixels from the top. */
  tops: number[]
}

/** The names and values of all indicators, each on its own part of the chart. */
export function Legend({ indicators, onChange, bars, at, decimals, tops }: Props) {
  const results = useMemo(() => indicators.map((i) => (i.hidden ? [] : calculate(i, bars))), [indicators, bars])
  // The first pane has the prices. A hidden indicator has no chart of its own, so its row goes there.
  const own = indicators.filter((i) => isOwnChart(i) && !i.hidden)
  if (indicators.length === 0) return null
  return (
    <ul aria-label="Indicators on the chart" className="pointer-events-none text-xs tabular-nums">
      {indicators.map((indicator, i) => {
        const pane = own.indexOf(indicator) + 1
        const { lines } = INDICATORS[indicator.kind]
        const values = (results[i] ?? []).map((line) => line[at] ?? null)
        return (
          <li
            key={indicator.id}
            className={`group flex min-h-6 w-fit items-center gap-x-1 ${pane > 0 ? 'absolute left-3' : ''} ${indicator.hidden ? 'opacity-50' : ''}`}
            style={pane > 0 ? { top: (tops[pane] ?? 0) + 4 } : undefined}
          >
            <span className="flex gap-x-2 rounded bg-panel/70 pr-1">
              <span className="text-muted">{titleOf(indicator)}</span>{' '}
              {values.map((value, n) => {
                if (value === null) return null
                const color = lines[n]?.columns ? (value >= 0 ? 'var(--color-buy)' : 'var(--color-sell)') : indicator.colors[n]
                return (
                  <span key={lines[n]?.name} title={lines[n]?.name} style={{ color }}>
                    {textOf(indicator, value, decimals)}
                  </span>
                )
              })}
              {!indicator.hidden && bars.length > 0 && values.every((v) => v === null) && <span className="text-muted">needs more candles</span>}
            </span>
            <span className="pointer-events-auto flex rounded bg-panel opacity-0 group-hover:opacity-100 focus-within:opacity-100 pointer-coarse:opacity-100">
              <IndicatorActions indicator={indicator} indicators={indicators} onChange={onChange} />
            </span>
          </li>
        )
      })}
    </ul>
  )
}
