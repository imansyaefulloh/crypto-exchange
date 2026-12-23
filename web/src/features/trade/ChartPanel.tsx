import { lazy, Suspense, useState } from 'react'
import { ErrorBoundary } from '../../components/ErrorBoundary'
import type { Market } from './api'
import { INTERVALS, type Interval } from './candles'

// The chart library is large. Loading it later lets the rest appear sooner.
const Chart = lazy(() => import('./Chart'))

export function ChartPanel({ market }: { market: Market }) {
  const [interval, setInterval] = useState<Interval>('1m')
  return (
    <section aria-label="Chart" className="flex min-w-0 flex-col rounded bg-panel">
      <div role="group" aria-label="Candle length" className="flex gap-1 border-b border-line px-3 py-1.5 text-xs">
        {INTERVALS.map((name) => (
          <button
            key={name}
            type="button"
            aria-pressed={name === interval}
            onClick={() => {
              setInterval(name)
            }}
            className={`rounded px-2 py-1 ${name === interval ? 'font-semibold text-accent' : 'text-muted'}`}
          >
            {name}
          </button>
        ))}
      </div>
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
