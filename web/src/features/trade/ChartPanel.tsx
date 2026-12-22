import { lazy, Suspense, useState } from 'react'
import { ErrorBoundary } from '../../components/ErrorBoundary'
import type { Market } from './api'
import { INTERVALS, type Interval } from './candles'

// The chart library is large. Loading it later lets the rest appear sooner.
const Chart = lazy(() => import('./Chart'))

export function ChartPanel({ market }: { market: Market }) {
  const [interval, setInterval] = useState<Interval>('1m')
  return (
    <section aria-label="Chart" className="rounded-lg border border-line bg-panel p-4">
      <div role="group" aria-label="Candle length" className="mb-2 flex gap-1 text-sm">
        {INTERVALS.map((name) => (
          <button
            key={name}
            type="button"
            aria-pressed={name === interval}
            onClick={() => {
              setInterval(name)
            }}
            className={`rounded px-2 py-1 ${name === interval ? 'bg-line font-semibold text-accent' : 'text-muted'}`}
          >
            {name}
          </button>
        ))}
      </div>
      <ErrorBoundary key={interval} fallback={<p className="grid h-72 place-items-center text-sm text-muted md:h-96">The chart can't be shown.</p>}>
        <Suspense fallback={<p className="grid h-72 place-items-center text-sm text-muted md:h-96">Loading…</p>}>
          <Chart market={market} interval={interval} />
        </Suspense>
      </ErrorBoundary>
      <p className="mt-2 text-xs text-muted">
        Charts by{' '}
        <a href="https://www.tradingview.com/" target="_blank" rel="noreferrer" className="underline">
          TradingView Lightweight Charts™
        </a>
        . Copyright © TradingView, Inc.
      </p>
    </section>
  )
}
