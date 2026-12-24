import { createSeriesMarkers, LineStyle, type IChartApi, type ISeriesApi, type ISeriesMarkersPluginApi, type ISeriesPrimitive, type SeriesType, type Time, type UTCTimestamp } from 'lightweight-charts'
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react'
import { ErrorMessage } from '../../../components/form'
import { Pnl } from '../../../components/table'
import { formatDecimal, formatUsdt, toCents } from '../../../lib/format'
import { useFillHistory } from '../../history/api'
import { useBalance } from '../../wallet/api'
import { useBook, useCancelOrder, useOpenOrders, usePlaceOrder, useSetTriggers, type Market, type PlacedOrder } from '../api'
import type { PriceBar } from '../priceBars'
import { FlipDialog } from './FlipDialog'
import { BUY, fillMarks, flipPlan, SELL, spread, tradeLines, type Shown, type TradeLine } from './trades'
import { useFlip } from './useFlip'

/** The chart on which the trades are drawn. */
export interface Surface {
  chart: IChartApi
  series: ISeriesApi<SeriesType>
  /** The chart no longer exists, so nothing can be taken off it. */
  removed: boolean
}

interface Props {
  surface: Surface
  market: Market
  bars: PriceBar[]
  /** The bar under the pointer, or the newest one. */
  at: number
  shown: Shown
  /** The names and values in the top left corner. */
  corner: RefObject<HTMLElement | null>
  /** Somebody is drawing, so the labels must not be in the way. */
  passive: boolean
  onPlaced: (order: PlacedOrder) => void
}

/** The oldest pages of a very active trader would take too many requests. */
const MAX_PAGES = 4

/** The position, orders, and old trades of the user, with buttons to change them. */
export function TradesOnChart({ surface, market, bars, at, shown, corner, passive, onPlaced }: Props) {
  const account = useBalance()
  const position = account.data?.positions.find((p) => p.symbol === market.symbol)
  const { orders } = useOpenOrders(market.symbol)
  const bestBid = useBook(market.symbol).data?.bids[0]?.[0]
  const { place, isPending: isClosing, error: closeError } = usePlaceOrder(onPlaced)
  const cancel = useCancelOrder()
  const triggers = useSetTriggers(market.symbol)
  const flip = useFlip(onPlaced)
  const [asking, setAsking] = useState(false)
  const [closedError, setClosedError] = useState<Error | null>(null)
  const box = useRef<HTMLUListElement>(null)

  const lines = tradeLines(shown, market, position, orders)
  // New prices arrive all the time, but the lines rarely change.
  const drawn = JSON.stringify(lines.map(({ price, color, kind }) => ({ price, color, dashed: kind !== 'position' })))
  useEffect(() => {
    const { series } = surface
    const added = (JSON.parse(drawn) as { price: number; color: string; dashed: boolean }[]).map(({ price, color, dashed }) =>
      series.createPriceLine({ price, color, lineWidth: 1, lineStyle: dashed ? LineStyle.Dashed : LineStyle.Solid, axisLabelVisible: true, title: '' }),
    )
    return () => {
      if (!surface.removed) added.forEach((line) => { series.removePriceLine(line) })
    }
  }, [surface, drawn])

  // The library doesn't tell when the prices move, but it paints then.
  useEffect(() => {
    const primitive: ISeriesPrimitive = { paneViews: () => [{ renderer: () => ({ draw: () => { if (box.current) arrange(box.current, surface, corner.current) } }) }] }
    surface.series.attachPrimitive(primitive)
    return () => {
      if (!surface.removed) surface.series.detachPrimitive(primitive)
    }
  }, [surface, corner])
  useLayoutEffect(() => {
    if (box.current && !surface.removed) arrange(box.current, surface, corner.current)
  })

  const error = flip.error ?? closeError ?? cancel.error ?? triggers.error
  const plan = asking && position && !position.closing ? flipPlan(position, market, account.data?.available ?? '0', bestBid) : null

  function content(line: TradeLine): ReactNode {
    switch (line.kind) {
      case 'position':
        if (!position) return null
        return (
          <>
            <Part><Pnl value={toCents(position.unrealized_pnl)}>{formatUsdt(toCents(position.unrealized_pnl))}</Pnl></Part>
            <Part>{`${position.side === 'long' ? 'Long' : 'Short'} ${formatDecimal(position.quantity, market.quantity_decimals)}`}</Part>
            {flip.isPending && <Part muted>Flipping…</Part>}
            {!flip.isPending && position.closing && <Part muted>Closing…</Part>}
            {!flip.isPending && !position.closing && (
              <>
                <Action name="Flip position" disabled={isClosing} onClick={() => { setAsking(true) }}>
                  <path d="M5 13V3M2.5 5.5 5 3l2.5 2.5M11 3v10M8.5 10.5 11 13l2.5-2.5" />
                </Action>
                <Action
                  name="Close position"
                  disabled={isClosing}
                  onClick={() => {
                    const side = position.side === 'long' ? 'sell' : 'buy'
                    place({ symbol: market.symbol, side, type: 'market', quantity: position.quantity, reduce_only: true })
                  }}
                >
                  <Cross />
                </Action>
              </>
            )}
          </>
        )
      case 'liquidation':
        return <Part>Liquidation</Part>
      case 'take_profit':
      case 'stop_loss': {
        const isTake = line.kind === 'take_profit'
        const other = isTake ? position?.stop_loss : position?.take_profit
        return (
          <>
            <Part>{isTake ? 'Take-profit' : 'Stop-loss'}</Part>
            <Part><Pnl value={toCents(line.profit)}>{formatUsdt(toCents(line.profit))}</Pnl></Part>
            {!position?.closing && (
              <Action
                name={isTake ? 'Remove take-profit' : 'Remove stop-loss'}
                disabled={triggers.isPending}
                onClick={() => { triggers.mutate(other ? { take_profit: isTake ? '' : other, stop_loss: isTake ? other : '' } : null) }}
              >
                <Cross />
              </Action>
            )}
          </>
        )
      }
      case 'order':
        return (
          <>
            <Part>{line.order.side === 'buy' ? 'Limit buy' : 'Limit sell'}</Part>
            <Part>{formatDecimal(line.rest, market.quantity_decimals)}</Part>
            <Action name="Cancel order" disabled={cancel.isPending} onClick={() => { cancel.mutate(line.order.id) }}>
              <Cross />
            </Action>
          </>
        )
    }
  }

  return (
    <>
      <div className="pointer-events-none absolute top-0 left-0 z-10 overflow-hidden">
        <ul ref={box} aria-label="Your trades on the chart" className="relative text-xs tabular-nums">
          {lines.map((line) => (
            <li
              key={line.id}
              data-price={line.price}
              data-pinned={line.kind === 'position' || line.kind === 'liquidation' ? '' : undefined}
              // At the right, it would cover the newest candles.
              className={`group absolute top-0 left-2 -mt-3.25 flex h-6.5 items-stretch rounded-sm border bg-panel whitespace-nowrap ${passive ? 'opacity-50' : 'pointer-events-auto'}`}
              style={{ borderColor: line.color }}
            >
              <span aria-hidden="true" className="hidden items-center pl-1.5 text-muted group-data-off:flex">
                <span className="group-data-[off=down]:hidden">↑</span>
                <span className="group-data-[off=up]:hidden">↓</span>
              </span>
              {content(line)}
            </li>
          ))}
        </ul>
      </div>
      {shown.history && <Fills surface={surface} market={market} bars={bars} at={at} />}
      {error && error !== closedError && (
        <div className="absolute inset-x-0 bottom-10 z-10 mx-auto flex w-fit max-w-full items-center gap-1 rounded bg-panel px-2">
          <ErrorMessage error={error.message} />
          <button type="button" aria-label="Close this message" className="text-lg leading-none text-muted hover:text-slate-100" onClick={() => { setClosedError(error) }}>
            ×
          </button>
        </div>
      )}
      {plan && position && (
        <FlipDialog
          position={position} market={market} plan={plan}
          onClose={() => { setAsking(false) }}
          onFlip={() => {
            setAsking(false)
            flip.mutate(plan)
          }}
        />
      )}
    </>
  )
}

/**
 * Puts each label next to its price. This happens on every paint, so it goes
 * around React. A position and its liquidation stay at the edge when their
 * price is out of sight, because they matter all the time.
 */
function arrange(list: HTMLElement, { chart, series }: Surface, corner: HTMLElement | null) {
  const { width, height } = chart.paneSize()
  list.style.width = `${String(width)}px`
  list.style.height = `${String(height)}px`
  const labels: { element: HTMLElement; y: number }[] = []
  for (const element of list.querySelectorAll<HTMLElement>(':scope > li')) {
    const y = series.priceToCoordinate(Number(element.dataset.price))
    const off = y === null ? null : y < 0 ? 'up' : y > height ? 'down' : undefined
    const visible = off === undefined || (off !== null && element.dataset.pinned !== undefined)
    element.style.visibility = visible ? 'visible' : 'hidden'
    if (off) element.dataset.off = off
    else delete element.dataset.off
    if (visible) labels.push({ element, y: y ?? 0 })
  }
  // On a very large screen, the labels are larger too.
  const gap = (labels[0]?.element.offsetHeight ?? 0) + 3
  const places = spread(labels.map((l) => l.y), gap, height, corner?.offsetHeight)
  labels.forEach(({ element }, i) => { element.style.transform = `translateY(${String(Math.round(places[i] ?? 0))}px)` })
}

function Part({ muted = false, children }: { muted?: boolean; children: ReactNode }) {
  return <span className={`flex items-center px-1.5 not-first:border-l not-first:border-line ${muted ? 'text-muted' : ''}`}>{children}</span>
}

function Action({ name, disabled, onClick, children }: { name: string; disabled: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      title={name}
      aria-label={name}
      disabled={disabled}
      className="flex w-6 items-center justify-center border-l border-line -outline-offset-2 text-muted hover:bg-line hover:text-slate-100 disabled:opacity-40"
      onClick={onClick}
    >
      <svg aria-hidden="true" viewBox="0 0 16 16" className="size-3.5 fill-none stroke-current" strokeWidth="1.5">
        {children}
      </svg>
    </button>
  )
}

const Cross = () => <path d="m4 4 8 8M12 4l-8 8" />

/** Arrows at the bars in which the user traded, and the details of the bar under the pointer. */
function Fills({ surface, market, bars, at }: Pick<Props, 'surface' | 'market' | 'bars' | 'at'>) {
  const { data, hasNextPage, isFetching, isError, fetchNextPage } = useFillHistory(market.symbol)
  const marks = useMemo(() => fillMarks(data?.pages.flatMap((p) => p.items) ?? [], bars, market), [data, bars, market])
  const oldest = data?.pages.at(-1)?.items.at(-1)?.created_at
  const first = bars[0]?.time
  const needsMore =
    hasNextPage && !isFetching && !isError && data !== undefined && data.pages.length < MAX_PAGES &&
    oldest !== undefined && first !== undefined && Date.parse(oldest) / 1000 > first
  useEffect(() => {
    if (needsMore) void fetchNextPage()
  }, [needsMore, fetchNextPage])

  const markers = useRef<ISeriesMarkersPluginApi<Time> | null>(null)
  useEffect(() => {
    // By default, the prices are scaled to make room for the arrows, so the chart would jump.
    const added = createSeriesMarkers(surface.series, [], { autoScale: false })
    markers.current = added
    return () => {
      if (!surface.removed) added.detach()
    }
  }, [surface])
  useEffect(() => {
    if (surface.removed) return
    markers.current?.setMarkers(
      marks.map(({ bar, side }) => ({
        time: (bars[bar]?.time ?? 0) as UTCTimestamp,
        position: side === 'buy' ? 'belowBar' : 'aboveBar', shape: side === 'buy' ? 'arrowUp' : 'arrowDown',
        color: side === 'buy' ? BUY : SELL, text: side === 'buy' ? 'B' : 'S',
      })),
    )
  }, [surface, marks, bars])

  const here = marks.filter((m) => m.bar === at)
  if (here.length === 0) return null
  return (
    <p className="pointer-events-none absolute bottom-8 left-1/2 z-10 flex -translate-x-1/2 whitespace-nowrap gap-x-3 rounded bg-panel/80 px-1 text-xs tabular-nums">
      {here.map(({ side, quantity, price }) => (
        <span key={side} className={side === 'buy' ? 'text-buy' : 'text-sell'}>
          {`${side === 'buy' ? 'Bought' : 'Sold'} ${formatDecimal(quantity, market.quantity_decimals)} at ${formatDecimal(price, market.price_decimals)}`}
        </span>
      ))}
    </p>
  )
}
