import {
  AreaSeries,
  BarSeries,
  BaselineSeries,
  CandlestickSeries,
  createChart,
  CrosshairMode,
  HistogramSeries,
  LineSeries,
  TickMarkType,
  type IChartApi,
  type ISeriesApi,
  type LogicalRange,
  type SeriesType,
  type UTCTimestamp,
} from 'lightweight-charts'
import { useEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import { ErrorMessage } from '../../components/form'
import { formatDecimal } from '../../lib/format'
import type { Market, PlacedOrder } from './api'
import { useCandles, type Candle } from './candles'
import { CHART_TYPES, type ChartType } from './chartTypes'
import { ColumnView } from './columns'
import { DrawingEngine, type Listener, type Settings } from './drawings/engine'
import { SelectionBar } from './drawings/SelectionBar'
import { TOOLS } from './drawings/tools'
import type { Bar } from './drawings/types'
import { isOwnChart, type Indicator } from './indicators/catalog'
import { IndicatorLayer } from './indicators/layer'
import { Legend } from './indicators/Legend'
import { minutesOf, type Interval } from './intervals'
import type { Shown } from './onChart/trades'
import { TradesOnChart, type Surface } from './onChart/TradesOnChart'
import { PriceScale } from './priceScale/PriceScale'
import type { ScaleSettings } from './priceScale/scale'
import { priceBars, type PriceBar } from './priceBars'

// The same colors as in index.css. A canvas can't read them from there.
const BUY = '#2ebd85'
const SELL = '#f6637a'
const LINE = '#2b3139'
const MUTED = '#929aa5'
const BLUE = '#2962ff'

interface Parts {
  chart: IChartApi
  prices: ISeriesApi<SeriesType>
  volumes: ISeriesApi<'Histogram'>
  drawn: PriceBar[]
  engine: DrawingEngine
  layer: IndicatorLayer | null
}

interface Props extends Pick<Listener, 'onDrawings' | 'onTool'> {
  market: Market
  interval: Interval
  type: ChartType
  indicators: Indicator[]
  onIndicators: (indicators: Indicator[]) => void
  /** The volume counts as one too. */
  indicatorsHidden: boolean
  /** Null for visitors. */
  trades: Shown | null
  onPlaced: (order: PlacedOrder) => void
  scale: ScaleSettings
  onScale: (scale: ScaleSettings) => void
  settings: Settings
}

/** Draws one market and interval. Use a key to start again for another one. */
export default function Chart({ market, interval, type, indicators, onIndicators, indicatorsHidden, trades, onPlaced, scale, onScale, settings, onDrawings, onTool }: Props) {
  const { candles, isSuccess, error } = useCandles(market.symbol, interval)
  const box = useRef<HTMLDivElement>(null)
  const corner = useRef<HTMLDivElement>(null)
  const parts = useRef<Parts | null>(null)
  const listener = useRef({ onDrawings, onTool })
  // The part in sight, for the next chart type.
  const place = useRef<LogicalRange | null>(null)
  const [selected, setSelected] = useState<string | null>(null)
  // The bar under the pointer.
  const [hovered, setHovered] = useState<number | null>(null)
  const [tops, setTops] = useState<number[]>([])
  const [surface, setSurface] = useState<Surface | null>(null)
  const bars = useMemo(
    () => priceBars(type, candles.map(chartBar), minutesOf(interval) * 60, 10 ** -market.price_decimals),
    [type, candles, interval, market.price_decimals],
  )

  useEffect(() => {
    listener.current = { onDrawings, onTool }
  })

  useEffect(() => {
    if (!box.current) return
    const chart = createChart(box.current, chartOptions(interval))
    const prices = addPrices(chart, type)
    prices.applyOptions({ priceFormat: { type: 'price', precision: market.price_decimals, minMove: 10 ** -market.price_decimals } })
    const volumes = chart.addSeries(HistogramSeries, { priceScaleId: '', priceFormat: { type: 'volume' }, lastValueVisible: false, priceLineVisible: false })
    volumes.priceScale().applyOptions({ scaleMargins: { top: 0.8, bottom: 0 } })
    const engine = new DrawingEngine(
      {
        chart, series: prices, length: minutesOf(interval) * 60, tick: 10 ** -market.price_decimals,
        formatPrice: (price) => formatDecimal(price.toFixed(market.price_decimals), market.price_decimals),
      },
      box.current,
      {
        onDrawings: (drawings) => { listener.current.onDrawings(drawings) },
        onTool: (tool) => { listener.current.onTool(tool) },
        onSelect: setSelected,
      },
    )
    prices.attachPrimitive(engine)
    parts.current = { chart, prices, volumes, drawn: [], engine, layer: null }
    const current: Surface = { chart, series: prices, removed: false }
    setSurface(current)
    chart.subscribeCrosshairMove(({ logical }) => { setHovered(logical ?? null) })
    const resize = () => {
      chart.applyOptions({ layout: { fontSize: fontSize() } })
    }
    window.addEventListener('resize', resize)
    if (type === 'baseline') chart.timeScale().subscribeVisibleLogicalRangeChange(() => { if (parts.current) centerBaseline(parts.current) })
    return () => {
      place.current = hasOwnPlaces(type) ? null : chart.timeScale().getVisibleLogicalRange()
      window.removeEventListener('resize', resize)
      parts.current = null
      current.removed = true
      engine.destroy()
      setSelected(null)
      setHovered(null)
      chart.remove()
    }
  }, [market.price_decimals, interval, type])

  useEffect(() => {
    if (!parts.current) return
    draw(parts.current, type, bars)
    if (type === 'baseline') centerBaseline(parts.current)
    if (place.current && !hasOwnPlaces(type)) parts.current.chart.timeScale().setVisibleLogicalRange(place.current)
    place.current = null
  }, [bars, market.price_decimals, interval, type])

  useEffect(() => {
    parts.current?.engine.update(settings)
  }, [settings, market.price_decimals, interval, type])

  useEffect(() => {
    // Without the volume, the prices get its room.
    parts.current?.volumes.applyOptions({ visible: !indicatorsHidden })
    parts.current?.prices.priceScale().applyOptions({ scaleMargins: { top: 0.05, bottom: indicatorsHidden ? 0.05 : 0.25 } })
  }, [indicatorsHidden, market.price_decimals, interval, type])

  useEffect(() => {
    const now = parts.current
    if (!now || indicatorsHidden) return
    const layer = new IndicatorLayer(now.chart, indicators.filter((i) => !i.hidden), { price: market.price_decimals, quantity: market.quantity_decimals }, scale.priceOnly)
    layer.draw(now.drawn, 0)
    now.layer = layer
    // The names must follow when somebody drags the line between two panes.
    let observer: ResizeObserver | null = null
    let frame = 0
    const follow = () => {
      const elements = now.chart.panes().map((pane) => pane.getHTMLElement())
      if (elements.length < 2) return
      // The library adds a pane to the page only when it paints the next time.
      if (elements.includes(null)) {
        frame = requestAnimationFrame(follow)
        return
      }
      observer = new ResizeObserver(() => {
        const top = box.current?.getBoundingClientRect().top ?? 0
        setTops(elements.map((e) => (e?.getBoundingClientRect().top ?? 0) - top))
      })
      for (const e of elements) if (e) observer.observe(e)
    }
    follow()
    return () => {
      cancelAnimationFrame(frame)
      observer?.disconnect()
      // If the whole chart is gone, so are its lines.
      if (parts.current !== now) return
      layer.destroy()
      now.layer = null
    }
  }, [indicators, indicatorsHidden, scale.priceOnly, market.price_decimals, market.quantity_decimals, interval, type])

  const drawing = settings.drawings.find((d) => d.id === selected)

  const at = hovered !== null && hovered >= 0 && hovered < bars.length ? hovered : bars.length - 1
  // Renko and the like can have several bars for one candle, or none.
  const hoveredCandle = at < bars.length - 1 ? candles.findLast((c) => Date.parse(c.time) / 1000 <= (bars[at]?.time ?? 0)) : undefined
  const last = candles.at(-1)
  const shown = hoveredCandle ?? last
  const panes = indicatorsHidden ? 0 : indicators.filter((i) => isOwnChart(i) && !i.hidden).length
  const summary = last ? `The last price is ${formatDecimal(last.close, market.price_decimals)}.` : 'No trades yet.'
  return (
    <div className="relative xl:h-full">
      <div ref={box} role="img" aria-label={`Price chart of ${market.symbol}, ${interval} candles${type === 'candles' ? '' : ` as ${CHART_TYPES[type]}`}. ${summary}`} className="h-[calc(18rem+var(--panes)*5rem)] md:h-[calc(24rem+var(--panes)*6rem)] xl:h-full" style={{ '--panes': panes } as CSSProperties} />
      {shown && !error && (
        <div ref={corner} className="pointer-events-none absolute top-0 left-0 z-10 pt-2 pl-3">
          <p aria-hidden="true" className="flex flex-wrap gap-x-3 text-xs text-muted tabular-nums">
            {(['open', 'high', 'low', 'close'] as const).map((name) => (
              <span key={name}>
                {name.charAt(0).toUpperCase()}{' '}
                <span className={Number(shown.close) >= Number(shown.open) ? 'text-buy' : 'text-sell'}>
                  {formatDecimal(shown[name], market.price_decimals)}
                </span>
              </span>
            ))}
          </p>
          {!indicatorsHidden && (
            <Legend
              indicators={indicators} onChange={onIndicators} bars={bars} at={at} tops={tops}
              decimals={{ price: market.price_decimals, quantity: market.quantity_decimals }}
            />
          )}
        </div>
      )}
      {surface && last && !error && (
        <PriceScale surface={surface} box={box} interval={interval} lastPrice={bars.at(-1)?.close ?? 0} settings={scale} onChange={onScale} />
      )}
      {trades && surface && last && !error && (
        <TradesOnChart surface={surface} market={market} bars={bars} at={at} shown={trades} corner={corner} passive={settings.tool !== null} onPlaced={onPlaced} />
      )}
      {/* While everything is locked, only the toolbar can unlock it. */}
      {drawing && !settings.locked && (
        <div className="absolute top-8 left-1/2 z-10 -translate-x-1/2">
          <SelectionBar
            name={TOOLS[drawing.kind].name}
            locked={drawing.locked === true}
            onLocked={(locked) => { onDrawings(settings.drawings.map((d) => (d === drawing ? { ...d, locked } : d))) }}
            onDelete={() => { onDrawings(settings.drawings.filter((d) => d !== drawing)) }}
          />
        </div>
      )}
      {(!last || error) && (
        <div className="absolute inset-0 grid place-items-center bg-panel text-sm text-muted">
          {error ? <ErrorMessage error={error.message} /> : <p>{isSuccess ? 'The chart starts with the first trade.' : 'Loading…'}</p>}
        </div>
      )}
    </div>
  )
}

/** These types don't have one place for each candle. */
const hasOwnPlaces = (type: ChartType) => ['renko', 'lineBreak', 'kagi', 'pointFigure'].includes(type)

function addPrices(chart: IChartApi, type: ChartType): ISeriesApi<SeriesType> {
  // Letters and turns need more room than candles.
  if (hasOwnPlaces(type)) chart.timeScale().applyOptions({ barSpacing: 12 })
  switch (type) {
    case 'bars':
      return chart.addSeries(BarSeries, { upColor: BUY, downColor: SELL })
    case 'line':
      return chart.addSeries(LineSeries, { color: BLUE, lineWidth: 2 })
    case 'area':
      return chart.addSeries(AreaSeries, { lineColor: BLUE, topColor: `${BLUE}66`, bottomColor: `${BLUE}00`, lineWidth: 2 })
    case 'baseline':
      return chart.addSeries(BaselineSeries, {
        topLineColor: BUY, topFillColor1: `${BUY}47`, topFillColor2: `${BUY}0d`,
        bottomLineColor: SELL, bottomFillColor1: `${SELL}0d`, bottomFillColor2: `${SELL}47`, lineWidth: 2,
      })
    case 'kagi':
    case 'pointFigure':
      return chart.addCustomSeries(new ColumnView(BUY, SELL), { color: MUTED })
    default:
      return chart.addSeries(CandlestickSeries, {
        upColor: BUY, downColor: SELL, wickUpColor: BUY, wickDownColor: SELL, borderUpColor: BUY, borderDownColor: SELL, borderVisible: type === 'hollow',
      })
  }
}

/** What the chart library wants to know about the bar with this number. */
function pointOf(type: ChartType, bars: PriceBar[], i: number) {
  const bar = bars[i]
  if (!bar) throw new Error('no such bar')
  const { open, high, low, close, thick, turn, box } = bar
  const point = { time: bar.time as UTCTimestamp, open, high, low, close, thick, turn, box }
  if (type === 'line' || type === 'area' || type === 'baseline') return { time: point.time, value: bar.close }
  if (type !== 'hollow') return point
  // The body tells whether the price rose within the candle, and the color whether it rose since the one before.
  const color = bar.close >= (bars[i - 1]?.close ?? bar.open) ? BUY : SELL
  return { ...point, color: bar.close > bar.open ? 'transparent' : color, borderColor: color, wickColor: color }
}

const isSame = (a?: PriceBar, b?: PriceBar) =>
  a === b || (a !== undefined && b !== undefined && (['time', 'open', 'high', 'low', 'close', 'volume', 'bought', 'thick', 'turn', 'box'] as const).every((key) => a[key] === b[key]))

/** Usually only the last bar has changed, and drawing just that is cheap. */
function draw(parts: Parts, type: ChartType, bars: PriceBar[]) {
  const { drawn, prices, volumes, engine } = parts
  let same = 0
  while (same < drawn.length && isSame(drawn[same], bars[same])) same++
  const last = drawn.length - 1
  // Older candles can still arrive. Then the last one has moved.
  const onlyEnd = last >= 0 && same >= last && bars[last]?.time === drawn[last]?.time
  if (onlyEnd) {
    bars.slice(same).forEach((bar, i) => {
      prices.update(pointOf(type, bars, same + i))
      volumes.update(volumeBar(bar))
    })
  } else {
    prices.setData(bars.map((_, i) => pointOf(type, bars, i)))
    volumes.setData(bars.map(volumeBar))
  }
  parts.drawn = bars
  engine.setBars(bars)
  parts.layer?.draw(bars, onlyEnd ? same : 0)
}

/** The baseline is in the middle of what is in sight, as on Binance. */
function centerBaseline({ chart, prices, drawn }: Parts) {
  const range = chart.timeScale().getVisibleLogicalRange()
  const closes = drawn.slice(Math.max(0, Math.floor(range?.from ?? 0)), Math.ceil(range?.to ?? drawn.length) + 1).map((b) => b.close)
  if (closes.length > 0) prices.applyOptions({ baseValue: { type: 'price', price: (Math.min(...closes) + Math.max(...closes)) / 2 } })
}

// The chart needs numbers. That is fine for drawing, but never for money.
const chartBar = (c: Candle): PriceBar => ({
  time: Date.parse(c.time) / 1000, open: Number(c.open), high: Number(c.high), low: Number(c.low), close: Number(c.close), volume: Number(c.volume),
  ...(c.buy_volume !== undefined && { bought: Number(c.buy_volume) }),
})
const volumeBar = (b: Bar) => ({ time: b.time as UTCTimestamp, value: b.volume, color: b.close >= b.open ? `${BUY}66` : `${SELL}66` })

/** The same size as the small text around the chart. A canvas doesn't know rem. */
const fontSize = () => 0.75 * (parseFloat(getComputedStyle(document.documentElement).fontSize) || 16)

function chartOptions(interval: Interval) {
  // Days, weeks, and months begin at midnight UTC. Everything shorter is shown in local time.
  const wholeDays = /[dwM]$/.test(interval)
  const timeZone = wholeDays ? 'UTC' : undefined
  const show = (time: unknown, options: Intl.DateTimeFormatOptions) => new Date(Number(time) * 1000).toLocaleString(undefined, { ...options, timeZone })
  const day = { day: 'numeric', month: 'short' } as const
  const clock = { hour: '2-digit', minute: '2-digit' } as const
  return {
    autoSize: true,
    // ChartPanel names TradingView below the chart, where everyone can read it.
    layout: { background: { color: 'transparent' }, textColor: MUTED, attributionLogo: false, fontSize: fontSize(), panes: { separatorColor: LINE } },
    grid: { vertLines: { color: LINE }, horzLines: { color: LINE } },
    // By default, it jumps to the closing price of a candle.
    crosshair: { mode: CrosshairMode.Normal },
    rightPriceScale: { borderColor: LINE },
    timeScale: {
      borderColor: LINE,
      rightOffset: 4,
      timeVisible: !wholeDays,
      tickMarkFormatter: (time: unknown, type: TickMarkType) => show(time, type >= TickMarkType.Time ? clock : day),
    },
    localization: { timeFormatter: (time: unknown) => show(time, wholeDays ? day : { ...day, ...clock }) },
  }
}
