import { lazy, Suspense } from 'react'
import { ErrorBoundary } from '../../components/ErrorBoundary'
import { useStored, useStoredFlag } from '../../lib/useStored'
import { useSession } from '../auth/useSession'
import type { Market, PlacedOrder } from './api'
import { ChartTypes } from './ChartTypes'
import { parseChartType } from './chartTypes'
import { parseIndicators, writeIndicators, type Indicator } from './indicators/catalog'
import { IndicatorsButton } from './indicators/IndicatorsButton'
import { isInterval, type Interval } from './intervals'
import { ShownMenu } from './onChart/ShownMenu'
import { parseShown } from './onChart/trades'
import { Timeframes } from './Timeframes'

// The chart library is large. Loading it later lets the rest appear sooner.
const ChartArea = lazy(() => import('./ChartArea'))

export function ChartPanel({ market, onPlaced }: { market: Market; onPlaced: (order: PlacedOrder) => void }) {
  const isLoggedIn = Boolean(useSession().data)
  const [interval, setInterval] = useStored<Interval>('timeframe', (text) => (text && isInterval(text) ? text : '1m'), String)
  const [type, setType] = useStored('chartType', parseChartType, String)
  const [indicators, setIndicators] = useStored('indicators', parseIndicators, writeIndicators)
  const [indicatorsHidden, setIndicatorsHidden] = useStoredFlag('indicatorsHidden')
  const [shown, setShown] = useStored('tradesOnChart', parseShown, JSON.stringify)

  const changeIndicators = (next: Indicator[]) => {
    // Nobody wants to add something and not see it.
    if (next.length > indicators.length && indicatorsHidden) setIndicatorsHidden(false)
    setIndicators(next)
  }
  return (
    <section aria-label="Chart" className="flex min-w-0 flex-col rounded bg-panel">
      <div className="flex items-center border-b border-line text-xs">
        <Timeframes value={interval} onChange={setInterval} />
        <span aria-hidden="true" className="mr-1.5 ml-1 h-4 border-l border-line" />
        <ChartTypes value={type} onChange={setType} />
        <span aria-hidden="true" className="mx-1.5 h-4 border-l border-line" />
        <IndicatorsButton indicators={indicators} onChange={changeIndicators} />
        {isLoggedIn && (
          <>
            <span aria-hidden="true" className="mx-1.5 h-4 border-l border-line" />
            <ShownMenu shown={shown} onChange={setShown} />
          </>
        )}
      </div>
      <div className="relative flex-1">
      {/* On a wide screen, the chart is as tall as the book, whatever that needs. */}
      <div className="xl:absolute xl:inset-0">
      <ErrorBoundary fallback={<p className="grid h-72 place-items-center text-sm text-muted md:h-96 xl:h-full">The chart can't be shown.</p>}>
        <Suspense fallback={<p className="grid h-72 place-items-center text-sm text-muted md:h-96 xl:h-full">Loading…</p>}>
          <ChartArea
            market={market} interval={interval} type={type}
            indicators={indicators} onIndicators={changeIndicators}
            indicatorsHidden={indicatorsHidden} onIndicatorsHidden={setIndicatorsHidden}
            trades={isLoggedIn ? shown : null} onPlaced={onPlaced}
          />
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
