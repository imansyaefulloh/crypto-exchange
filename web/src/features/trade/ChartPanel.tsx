import { lazy, Suspense } from 'react'
import { ErrorBoundary } from '../../components/ErrorBoundary'
import { useStored } from '../../lib/useStored'
import type { Market } from './api'
import { isInterval, type Interval } from './intervals'
import { Timeframes } from './Timeframes'

// The chart library is large. Loading it later lets the rest appear sooner.
const Chart = lazy(() => import('./Chart'))

export function ChartPanel({ market }: { market: Market }) {
  const [interval, setInterval] = useStored<Interval>('timeframe', (text) => (text && isInterval(text) ? text : '1m'), String)
  return (
    <section aria-label="Chart" className="flex min-w-0 flex-col rounded bg-panel">
      <Timeframes value={interval} onChange={setInterval} />
      <div className="relative flex-1">
      {/* On a wide screen, the chart is as tall as the book, whatever that needs. */}
      <div className="xl:absolute xl:inset-0">
      <ErrorBoundary key={interval} fallback={<p className="grid h-72 place-items-center text-sm text-muted md:h-96 xl:h-full">The chart can't be shown.</p>}>
        <Suspense fallback={<p className="grid h-72 place-items-center text-sm text-muted md:h-96 xl:h-full">Loading…</p>}>
          <Chart market={market} interval={interval} />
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
