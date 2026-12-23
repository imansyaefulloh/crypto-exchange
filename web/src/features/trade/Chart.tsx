import {
  CandlestickSeries,
  createChart,
  HistogramSeries,
  TickMarkType,
  type IChartApi,
  type ISeriesApi,
  type UTCTimestamp,
} from 'lightweight-charts'
import { useEffect, useRef } from 'react'
import { ErrorMessage } from '../../components/form'
import { formatDecimal } from '../../lib/format'
import type { Market } from './api'
import { useCandles, type Candle } from './candles'
import type { Interval } from './intervals'

// The same colors as in index.css. A canvas can't read them from there.
const BUY = '#2ebd85'
const SELL = '#f6637a'
const LINE = '#2b3139'
const MUTED = '#929aa5'

interface Drawing {
  chart: IChartApi
  prices: ISeriesApi<'Candlestick'>
  volumes: ISeriesApi<'Histogram'>
  drawn: Candle[]
}

/** Draws one market and interval. Use a key to start again for another one. */
export default function Chart({ market, interval }: { market: Market; interval: Interval }) {
  const { candles, isSuccess, error } = useCandles(market.symbol, interval)
  const box = useRef<HTMLDivElement>(null)
  const drawing = useRef<Drawing | null>(null)

  useEffect(() => {
    if (!box.current) return
    const chart = createChart(box.current, chartOptions(interval))
    const prices = chart.addSeries(CandlestickSeries, {
      upColor: BUY, downColor: SELL, wickUpColor: BUY, wickDownColor: SELL, borderVisible: false,
      priceFormat: { type: 'price', precision: market.price_decimals, minMove: 10 ** -market.price_decimals },
    })
    const volumes = chart.addSeries(HistogramSeries, { priceScaleId: '', priceFormat: { type: 'volume' }, lastValueVisible: false, priceLineVisible: false })
    prices.priceScale().applyOptions({ scaleMargins: { top: 0.05, bottom: 0.25 } })
    volumes.priceScale().applyOptions({ scaleMargins: { top: 0.8, bottom: 0 } })
    drawing.current = { chart, prices, volumes, drawn: [] }
    const resize = () => {
      chart.applyOptions({ layout: { fontSize: fontSize() } })
    }
    window.addEventListener('resize', resize)
    return () => {
      window.removeEventListener('resize', resize)
      drawing.current = null
      chart.remove()
    }
  }, [market.price_decimals, interval])

  useEffect(() => {
    if (drawing.current) draw(drawing.current, candles)
  }, [candles, market.price_decimals, interval])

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
function draw(drawing: Drawing, candles: Candle[]) {
  const { drawn, prices, volumes } = drawing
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
  drawing.drawn = candles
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
