import { useState } from 'react'
import { ErrorBoundary } from '../../components/ErrorBoundary'
import { useStored, useStoredFlag } from '../../lib/useStored'
import type { Market, PlacedOrder } from './api'
import Chart from './Chart'
import { DrawingToolbar } from './drawings/DrawingToolbar'
import { parseDrawings, writeDrawings } from './drawings/saved'
import type { Magnet, ToolKind } from './drawings/types'
import type { ChartType } from './chartTypes'
import type { Indicator } from './indicators/catalog'
import type { Interval } from './intervals'
import { parseScale } from './priceScale/scale'
import type { Shown } from './onChart/trades'

interface Props {
  market: Market
  interval: Interval
  type: ChartType
  indicators: Indicator[]
  onIndicators: (indicators: Indicator[]) => void
  indicatorsHidden: boolean
  onIndicatorsHidden: (hidden: boolean) => void
  /** Null for visitors. */
  trades: Shown | null
  onPlaced: (order: PlacedOrder) => void
}

const parseMagnet = (text: string | null): Magnet => (text === 'weak' || text === 'strong' ? text : 'off')

/** The chart with its drawing tools. The drawings belong to a market, and stay when the interval changes. */
export default function ChartArea({ market, interval, type, indicators, onIndicators, indicatorsHidden, onIndicatorsHidden, trades, onPlaced }: Props) {
  const [drawings, setDrawings] = useStored(`drawings:${market.symbol}`, parseDrawings, writeDrawings)
  const [tool, setTool] = useState<ToolKind | null>(null)
  const [magnet, setMagnet] = useStored('magnet', parseMagnet, String)
  const [locked, setLocked] = useStoredFlag('drawingsLocked')
  const [hidden, setHidden] = useStoredFlag('drawingsHidden')
  const [scale, setScale] = useStored('priceScale', parseScale, JSON.stringify)

  const chooseTool = (next: ToolKind | null) => {
    setTool(next)
    // Nobody wants to draw something and not see it.
    if (next && hidden) setHidden(false)
  }
  return (
    <div className="flex h-full">
      <DrawingToolbar
        tool={tool} onTool={chooseTool}
        magnet={magnet} onMagnet={setMagnet}
        locked={locked} onLocked={setLocked}
        drawingsHidden={hidden} onDrawingsHidden={setHidden}
        indicatorsHidden={indicatorsHidden} onIndicatorsHidden={onIndicatorsHidden}
        count={drawings.length} onDeleteAll={() => { setDrawings([]) }}
      />
      <div className="min-w-0 flex-1">
        <ErrorBoundary key={interval} fallback={<p className="grid h-72 place-items-center text-sm text-muted md:h-96 xl:h-full">The chart can't be shown.</p>}>
          <Chart
            market={market} interval={interval} type={type}
            indicators={indicators} onIndicators={onIndicators} indicatorsHidden={indicatorsHidden} trades={trades} onPlaced={onPlaced} scale={scale} onScale={setScale}
            settings={{ drawings, tool, magnet, locked, hidden }} onDrawings={setDrawings} onTool={chooseTool}
          />
        </ErrorBoundary>
      </div>
    </div>
  )
}
