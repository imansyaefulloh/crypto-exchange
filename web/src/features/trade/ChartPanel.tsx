import { lazy, Suspense } from 'react'
import { ErrorBoundary } from '../../components/ErrorBoundary'
import { useStored } from '../../lib/useStored'
import type { Market } from './api'
import { ChartTypes } from './ChartTypes'
import { parseChartType } from './chartTypes'
import { isInterval, type Interval } from './intervals'
import { Timeframes } from './Timeframes'

// The chart library is large. Loading it later lets the rest appear sooner.
const ChartArea = lazy(() => import('./ChartArea'))

export function ChartPanel({ market }: { market: Market }) {
  const [interval, setInterval] = useStored<Interval>('timeframe', (text) => (text && isInterval(text) ? text : '1m'), String)
  const [type, setType] = useStored('chartType', parseChartType, String)
  return (
    <section aria-label="Chart" className="flex min-w-0 flex-col rounded bg-panel">
      <div className="flex items-center border-b border-line text-xs">
        <Timeframes value={interval} onChange={setInterval} />
        <span aria-hidden="true" className="mr-1.5 ml-1 h-4 border-l border-line" />
        <ChartTypes value={type} onChange={setType} />
      </div>
      <div className="relative flex-1">
      {/* On a wide screen, the chart is as tall as the book, whatever that needs. */}
      <div className="xl:absolute xl:inset-0">
      <ErrorBoundary fallback={<p className="grid h-72 place-items-center text-sm text-muted md:h-96 xl:h-full">The chart can't be shown.</p>}>
        <Suspense fallback={<p className="grid h-72 place-items-center text-sm text-muted md:h-96 xl:h-full">Loading…</p>}>
          <ChartArea market={market} interval={interval} type={type} />
        </Suspense>
      </ErrorBoundary>
      </div>
      </div>
      <p className="px-3 py-1 text-xs text-muted">
        Charts by{' '}
        <a href="https://www.tradingview.com/" target="_blank" rel="noreferrer" className="underline">
          TradingView Lightweight Charts™
        </a>
        . Copyright © TradingView, Inc.
      </p>
    </section>
  )
}
