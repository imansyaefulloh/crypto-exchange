import {
  CandlestickSeries,
  createChart,
  CrosshairMode,
  HistogramSeries,
  TickMarkType,
  type IChartApi,
  type ISeriesApi,
  type UTCTimestamp,
} from 'lightweight-charts'
import { useEffect, useRef, useState } from 'react'
import { ErrorMessage } from '../../components/form'
import { formatDecimal } from '../../lib/format'
import type { Market } from './api'
import { useCandles, type Candle } from './candles'
import { DrawingEngine, type Listener, type Settings } from './drawings/engine'
import { SelectionBar } from './drawings/SelectionBar'
import { TOOLS } from './drawings/tools'
import { minutesOf, type Interval } from './intervals'

// The same colors as in index.css. A canvas can't read them from there.
const BUY = '#2ebd85'
const SELL = '#f6637a'
const LINE = '#2b3139'
const MUTED = '#929aa5'

interface Parts {
  chart: IChartApi
  prices: ISeriesApi<'Candlestick'>
  volumes: ISeriesApi<'Histogram'>
  drawn: Candle[]
  engine: DrawingEngine
}

interface Props extends Pick<Listener, 'onDrawings' | 'onTool'> {
  market: Market
  interval: Interval
  /** The volume is the only indicator so far. */
  indicatorsHidden: boolean
  settings: Settings
}

/** Draws one market and interval. Use a key to start again for another one. */
export default function Chart({ market, interval, indicatorsHidden, settings, onDrawings, onTool }: Props) {
  const { candles, isSuccess, error } = useCandles(market.symbol, interval)
  const box = useRef<HTMLDivElement>(null)
  const parts = useRef<Parts | null>(null)
  const listener = useRef({ onDrawings, onTool })
  const [selected, setSelected] = useState<string | null>(null)

  useEffect(() => {
    listener.current = { onDrawings, onTool }
  })

  useEffect(() => {
    if (!box.current) return
    const chart = createChart(box.current, chartOptions(interval))
    const prices = chart.addSeries(CandlestickSeries, {
      upColor: BUY, downColor: SELL, wickUpColor: BUY, wickDownColor: SELL, borderVisible: false,
      priceFormat: { type: 'price', precision: market.price_decimals, minMove: 10 ** -market.price_decimals },
    })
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
    parts.current = { chart, prices, volumes, drawn: [], engine }
    const resize = () => {
      chart.applyOptions({ layout: { fontSize: fontSize() } })
    }
    window.addEventListener('resize', resize)
    return () => {
      window.removeEventListener('resize', resize)
      parts.current = null
      engine.destroy()
      setSelected(null)
      chart.remove()
    }
  }, [market.price_decimals, interval])

  useEffect(() => {
    if (parts.current) draw(parts.current, candles)
  }, [candles, market.price_decimals, interval])

  useEffect(() => {
    parts.current?.engine.update(settings)
  }, [settings, market.price_decimals, interval])

  useEffect(() => {
    // Without the volume, the prices get its room.
    parts.current?.volumes.applyOptions({ visible: !indicatorsHidden })
    parts.current?.prices.priceScale().applyOptions({ scaleMargins: { top: 0.05, bottom: indicatorsHidden ? 0.05 : 0.25 } })
  }, [indicatorsHidden, market.price_decimals, interval])

  const drawing = settings.drawings.find((d) => d.id === selected)

  const last = candles.at(-1)
  const summary = last ? `The last price is ${formatDecimal(last.close, market.price_decimals)}.` : 'No trades yet.'
  return (
    <div className="relative xl:h-full">
      <div ref={box} role="img" aria-label={`Price chart of ${market.symbol}, ${interval} candles. ${summary}`} className="h-72 md:h-96 xl:h-full" />
      {last && !error && (
        <p aria-hidden="true" className="pointer-events-none absolute top-2 left-3 z-10 flex flex-wrap gap-x-3 text-xs text-muted tabular-nums">
          {(['open', 'high', 'low', 'close'] as const).map((name) => (
            <span key={name}>
              {name.charAt(0).toUpperCase()}{' '}
              <span className={Number(last.close) >= Number(last.open) ? 'text-buy' : 'text-sell'}>
                {formatDecimal(last[name], market.price_decimals)}
              </span>
            </span>
          ))}
        </p>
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

/** Joined candles are new objects every time. Every trade adds volume, so it tells whether one has changed. */
const isSame = (a?: Candle, b?: Candle) => a === b || (a?.time === b?.time && a?.volume === b?.volume)

/** Usually only the last candle has changed, and drawing just that is cheap. */
function draw(parts: Parts, candles: Candle[]) {
  const { drawn, prices, volumes, engine } = parts
  let same = 0
  while (same < drawn.length && isSame(drawn[same], candles[same])) same++
  const last = drawn.length - 1
  // Older candles can still arrive. Then the last one has moved.
  if (last >= 0 && same >= last && candles[last]?.time === drawn[last]?.time) {
    for (const c of candles.slice(same)) {
      prices.update(priceBar(c))
      volumes.update(volumeBar(c))
    }
  } else {
    prices.setData(candles.map(priceBar))
    volumes.setData(candles.map(volumeBar))
  }
  parts.drawn = candles
  engine.setBars(candles.map((c) => ({ ...priceBar(c), volume: Number(c.volume) })))
}

const seconds = (c: Candle) => (Date.parse(c.time) / 1000) as UTCTimestamp

// The chart needs numbers. That is fine for drawing, but never for money.
const priceBar = (c: Candle) => ({ time: seconds(c), open: Number(c.open), high: Number(c.high), low: Number(c.low), close: Number(c.close) })
const volumeBar = (c: Candle) => ({ time: seconds(c), value: Number(c.volume), color: Number(c.close) >= Number(c.open) ? `${BUY}66` : `${SELL}66` })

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
    layout: { background: { color: 'transparent' }, textColor: MUTED, attributionLogo: false, fontSize: fontSize() },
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
