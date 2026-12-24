import { BLUE, RED, WHITE, fade } from './colors'
import type { Pixel, Point, Shape, Tool, View } from './types'

const MINUTE = 60
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

/** Shorter arrows would be only a head. */
const MIN_ARROW = 8
/** Between the area and its label, in pixels. */
const GAP = 8

/** With a real minus sign, but not before a zero, such as a difference that is too small to show. */
const signed = (value: number, text: string) => (value < 0 && /[1-9]/.test(text) ? `−${text}` : text)

function priceText(a: Point, b: Point, view: View) {
  const change = b.price - a.price
  const percent = a.price === 0 ? 0 : (change / Math.abs(a.price)) * 100
  return `${signed(change, view.formatPrice(Math.abs(change)))} (${signed(percent, Math.abs(percent).toFixed(2))}%)`
}

/** The two largest units that aren't zero, such as "3d 4h". */
function durationText(seconds: number) {
  const minutes = Math.round(Math.abs(seconds) / MINUTE) * MINUTE
  const units = [
    { count: Math.floor(minutes / DAY), unit: 'd' },
    { count: Math.floor((minutes % DAY) / HOUR), unit: 'h' },
    { count: (minutes % HOUR) / MINUTE, unit: 'm' },
  ]
  const text = units.filter((u) => u.count > 0).slice(0, 2).map((u) => String(u.count) + u.unit).join(' ')
  return signed(seconds, text || '0m')
}

function barsText(a: Point, b: Point, view: View) {
  const bars = view.barsBetween(a.time, b.time)
  // Without any bars there is nothing to count.
  const count = Number.isFinite(bars) ? bars : 0
  return `${signed(count, String(Math.abs(count)))} bars, ${durationText(b.time - a.time)}`
}

const short = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 2 })

function volumeText(a: Point, b: Point, view: View) {
  const from = Math.min(a.time, b.time)
  const to = Math.max(a.time, b.time)
  let sum = 0
  // Without the first bar, so that it's as many bars as the label says.
  for (const bar of view.bars) if (bar.time > from && bar.time <= to) sum += bar.volume
  // Rounded first, because 999.9999 is 1K.
  const volume = Math.round(sum * 1000) / 1000
  return `Vol ${volume < 1000 ? String(volume) : short.format(volume)}`
}

interface Parts {
  price?: boolean
  date?: boolean
  /** Lines at the edges where the measurement starts and ends. */
  edges?: boolean
}

function range(a: Point, b: Point, view: View, color: string, { price, date, edges }: Parts): Shape[] {
  const from = { x: view.x(a.time), y: view.y(a.price) }
  const to = { x: view.x(b.time), y: view.y(b.price) }
  const middle = { x: (from.x + to.x) / 2, y: (from.y + to.y) / 2 }
  const line = (start: Pixel, end: Pixel, arrow = false): Shape => ({ type: 'line', from: start, to: end, color, width: 1, arrow })

  const shapes: Shape[] = [
    { type: 'polygon', points: [from, { x: to.x, y: from.y }, to, { x: from.x, y: to.y }], fill: fade(color, 0.2) },
  ]
  if (edges && price) shapes.push(line(from, { x: to.x, y: from.y }), line({ x: from.x, y: to.y }, to))
  if (edges && date) shapes.push(line(from, { x: from.x, y: to.y }), line({ x: to.x, y: from.y }, to))
  if (price && Math.abs(to.y - from.y) >= MIN_ARROW) shapes.push(line({ x: middle.x, y: from.y }, { x: middle.x, y: to.y }, true))
  if (date && Math.abs(to.x - from.x) >= MIN_ARROW) shapes.push(line({ x: from.x, y: middle.y }, { x: to.x, y: middle.y }, true))

  const falls = b.price < a.price
  shapes.push({
    type: 'label',
    at: { x: middle.x, y: falls ? Math.max(from.y, to.y) + GAP : Math.min(from.y, to.y) - GAP },
    lines: [...(price ? [priceText(a, b, view)] : []), ...(date ? [barsText(a, b, view), volumeText(a, b, view)] : [])],
    color: WHITE,
    background: color,
    side: falls ? 'below' : 'above',
    keepInside: true,
  })
  return shapes
}

const blueLabels: Tool['priceLabels'] = (points) => points.map((p) => ({ price: p.price, color: BLUE }))

export const priceRange: Tool = {
  kind: 'priceRange',
  name: 'Price range',
  clicks: 2,
  icon: <path d="M5 5.5h18M5 22.5h18M14 9v10M11 12l3-3 3 3M11 16l3 3 3-3" />,
  shapes: ([a, b], view) => (a && b ? range(a, b, view, BLUE, { price: true, edges: true }) : []),
  priceLabels: blueLabels,
}

export const dateRange: Tool = {
  kind: 'dateRange',
  name: 'Date range',
  clicks: 2,
  icon: <path d="M5.5 5v18M22.5 5v18M9 14h10M12 11l-3 3 3 3M16 11l3 3-3 3" />,
  shapes: ([a, b], view) => (a && b ? range(a, b, view, BLUE, { date: true, edges: true }) : []),
  priceLabels: blueLabels,
}

export const datePriceRange: Tool = {
  kind: 'datePriceRange',
  name: 'Date and price range',
  clicks: 2,
  icon: <path d="M5 5h18v18H5zM10 20V8M7.5 10.5L10 8l2.5 2.5M8 18h12M17.5 15.5L20 18l-2.5 2.5" />,
  shapes: ([a, b], view) => (a && b ? range(a, b, view, BLUE, { price: true, date: true }) : []),
  priceLabels: blueLabels,
}

/** Red when the price falls, because it's a quick look and not a drawing to keep. */
const measureColor = (a?: Point, b?: Point) => (a && b && b.price < a.price ? RED : BLUE)

export const measure: Tool = {
  kind: 'measure',
  name: 'Measure',
  clicks: 2,
  icon: <path d="M4.5 18.5l14-14 5 5-14 14zM8 15l2 2M11 12l3 3M14 9l2 2M17 6l3 3" />,
  shapes: ([a, b], view) => (a && b ? range(a, b, view, measureColor(a, b), { price: true, date: true }) : []),
  priceLabels: (points) => points.map((p) => ({ price: p.price, color: measureColor(points[0], points[1]), always: true })),
}
