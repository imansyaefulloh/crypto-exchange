import type { ReactNode } from 'react'
import { fade, GRAY, GREEN, RED, WHITE } from './colors'
import type { Pixel, Point, Shape, Tool, View } from './types'

const ENTRY_LABEL = '#787b86'
/** About the height in pixels of a label with one line, and a small gap. */
const LABEL_HEIGHT = 30
/** Half of the entry's label, which has two lines. A lower area can't hold it. */
const LOWEST_AREA = 24

/** The saved points under a name. Target and stop always share their time. */
interface Forecast {
  left: number
  right: number
  entry: number
  target: number
  stop: number
}

const toPoints = ({ left, right, entry, target, stop }: Forecast): Point[] => [
  { time: left, price: entry },
  { time: right, price: target },
  { time: right, price: stop },
]

// Without toFixed, 3 * 0.1 would be 0.30000000000000004.
const round = (price: number, tick: number) => Number((Math.round(price / tick) * tick).toFixed(10))

const clamp = (value: number, min: number, max: number) => Math.max(min, Math.min(max, value))

function barLength({ bars }: View) {
  const last = bars.at(-1)
  const previous = bars.at(-2)
  return last && previous ? last.time - previous.time : 60
}

/** The price on its side of the entry, at least one tick away and above 0. */
function beside(entry: number, price: number, above: boolean, tick: number) {
  return round(above ? Math.max(price, entry + tick) : clamp(price, tick, entry - tick), tick)
}

/** How far the price went within the time of the forecast. */
function outcome({ left, right, entry, target, stop }: Forecast, view: View) {
  const long = target > entry
  let last: { time: number; price: number; closed: boolean } | undefined
  for (const bar of view.bars) {
    // The bar of the entry could have reached a price before the entry.
    if (bar.time <= left) continue
    if (bar.time > right) break
    // The stop goes first: we can't know the order within a bar, so be careful.
    if (long ? bar.low <= stop : bar.high >= stop) return { time: bar.time, price: stop, closed: true }
    if (long ? bar.high >= target : bar.low <= target) return { time: bar.time, price: target, closed: true }
    last = { time: bar.time, price: bar.close, closed: false }
  }
  return last
}

const area = (from: Pixel, to: Pixel, color: string): Shape => ({
  type: 'polygon',
  points: [from, { x: to.x, y: from.y }, to, { x: from.x, y: to.y }],
  fill: fade(color, 0.25),
})

function position(kind: 'longPosition' | 'shortPosition', name: string, icon: ReactNode): Tool {
  const long = kind === 'longPosition'

  function create(point: Point, view: View): Forecast {
    const { tick } = view
    // Two ticks leave room for a price below the entry that is above 0.
    const entry = Math.max(round(point.price, tick), round(2 * tick, tick))
    const y = view.y(entry)
    const distance = view.height * 0.17
    const above = beside(entry, view.priceAt(y - distance), true, tick)
    const below = beside(entry, view.priceAt(y + distance), false, tick)
    return {
      left: point.time,
      right: Math.max(view.timeAt(view.x(point.time) + view.width * 0.15), point.time + 5 * barLength(view)),
      entry,
      target: long ? above : below,
      stop: long ? below : above,
    }
  }

  /** Before the click there is only one point, and we show what it would become. */
  function read(points: Point[], view: View): Forecast | undefined {
    const [entry, target, stop] = points
    if (!entry) return undefined
    if (!target || !stop) return create(entry, view)
    return { left: entry.time, right: target.time, entry: entry.price, target: target.price, stop: stop.price }
  }

  function labels(forecast: Forecast, result: ReturnType<typeof outcome>, view: View): Shape[] {
    const { left, right, entry, target, stop } = forecast
    const x = (view.x(left) + view.x(right)) / 2
    const reward = Math.abs(target - entry)
    const risk = Math.abs(entry - stop)
    const profit = result ? (long ? result.price - entry : entry - result.price) : 0
    const describe = (title: string, distance: number) =>
      `${title}: ${view.formatPrice(distance)} (${((distance / entry) * 100).toFixed(3)}%)`

    const lines = [`Risk/reward ratio: ${String(Math.round((reward / risk) * 100) / 100)}`]
    if (result) {
      const sign = profit > 0 ? '+' : profit < 0 ? '-' : ''
      lines.unshift(`${result.closed ? 'Closed' : 'Open'} PnL: ${sign}${view.formatPrice(Math.abs(profit))}`)
    }

    // In a low area, the label of the entry would cover the others. Then it
    // goes past them: below, or above when there is no room.
    const y = view.y(entry)
    const top = Math.min(view.y(target), view.y(stop))
    const bottom = Math.max(view.y(target), view.y(stop))
    let place: { y: number; side: 'above' | 'middle' | 'below' } = { y, side: 'middle' }
    if (Math.min(y - top, bottom - y) < LOWEST_AREA) {
      const fits = bottom + 3 * LABEL_HEIGHT <= view.height
      place = fits ? { y: bottom + LABEL_HEIGHT, side: 'below' } : { y: top - LABEL_HEIGHT, side: 'above' }
    }

    return [
      { type: 'label', at: { x, y: view.y(target) }, lines: [describe('Target', reward)], color: WHITE, background: GREEN, side: long ? 'above' : 'below', keepInside: true },
      { type: 'label', at: { x, y: view.y(stop) }, lines: [describe('Stop', risk)], color: WHITE, background: RED, side: long ? 'below' : 'above', keepInside: true },
      { type: 'label', at: { x, y: place.y }, lines, color: WHITE, background: profit >= 0 ? GREEN : RED, side: place.side, keepInside: true },
    ]
  }

  return {
    kind,
    name,
    icon,
    clicks: 1,
    complete: ([point], view) => (point ? toPoints(create(point, view)) : []),

    shapes: (points, view, state) => {
      const forecast = read(points, view)
      if (!forecast) return []
      const { left, right, entry, target, stop } = forecast
      const start = { x: view.x(left), y: view.y(entry) }
      const x = view.x(right)
      const shapes: Shape[] = [
        area(start, { x, y: view.y(target) }, GREEN),
        area(start, { x, y: view.y(stop) }, RED),
      ]
      const result = outcome(forecast, view)
      const end = result && { x: view.x(result.time), y: view.y(result.price) }
      if (end) shapes.push(area(start, end, (long ? result.price >= entry : result.price <= entry) ? GREEN : RED))
      shapes.push({ type: 'line', from: start, to: { x, y: start.y }, color: GRAY, width: 1 })
      if (end) shapes.push({ type: 'line', from: start, to: end, color: GRAY, width: 1, dashed: true })
      if (state.selected || state.drafting) shapes.push(...labels(forecast, result, view))
      return shapes
    },

    handles: (points, view) => {
      const forecast = read(points, view)
      if (!forecast) return []
      const { left, right, entry, target, stop } = forecast
      const x = view.x(left)
      return [
        { x, y: view.y(target) },
        { x, y: view.y(stop) },
        { x, y: view.y(entry) },
        { x: view.x(right), y: view.y(entry) },
      ]
    },

    drag: (points, index, to, view) => {
      const forecast = read(points, view)
      if (!forecast) return points
      const { left, right, entry, target, stop } = forecast
      const { tick } = view
      switch (index) {
        case 0:
          return toPoints({ ...forecast, target: beside(entry, to.price, long, tick) })
        case 1:
          return toPoints({ ...forecast, stop: beside(entry, to.price, !long, tick) })
        case 2:
          return toPoints({
            ...forecast,
            left: Math.min(to.time, right - barLength(view)),
            // The entry stops before the others, so that they can stay.
            entry: round(clamp(to.price, Math.min(target, stop) + tick, Math.max(target, stop) - tick), tick),
          })
        case 3:
          return toPoints({ ...forecast, right: Math.max(to.time, left + barLength(view)) })
        default:
          return points
      }
    },

    priceLabels: ([entry, target, stop]) => [
      ...(target ? [{ price: target.price, color: GREEN, always: true }] : []),
      ...(entry ? [{ price: entry.price, color: ENTRY_LABEL, always: true }] : []),
      ...(stop ? [{ price: stop.price, color: RED, always: true }] : []),
    ],
  }
}

// The large area with the arrow is the profit: above for a long, below for a short.
export const longPosition = position(
  'longPosition',
  'Long position',
  <path d="M4.5 5.5h19M4.5 17.5h19M4.5 22.5h19M14 15V8.5M11 11.5l3-3 3 3" />,
)
export const shortPosition = position(
  'shortPosition',
  'Short position',
  <path d="M4.5 22.5h19M4.5 10.5h19M4.5 5.5h19M14 13v6.5M11 16.5l3 3 3-3" />,
)
