import { BLUE, fade } from './colors'
import type { Pixel, Point, Shape, Tool, View } from './types'

const LINE_GRAY = '#787b86'

const LEVELS: [level: number, color: string][] = [
  [0, LINE_GRAY],
  [0.236, '#f23645'],
  [0.382, '#ff9800'],
  [0.5, '#4caf50'],
  [0.618, '#089981'],
  [0.786, '#00bcd4'],
  [1, LINE_GRAY],
  [1.618, '#2962ff'],
  [2.618, '#f23645'],
  [3.618, '#9c27b0'],
  [4.236, '#e91e63'],
]

const LABEL_GAP = 6
/** A line or label this far above or below the pane can't be seen or clicked. */
const MARGIN = 20

const clamp = (value: number, max: number) => Math.min(Math.max(value, 0), max)

const pixel = (point: Point, view: View): Pixel => ({ x: view.x(point.time), y: view.y(point.price) })

/** Nothing when both points are at the same place, as right after a click. */
function dashed(a: Point, b: Point, view: View): Shape[] {
  const from = pixel(a, view)
  const to = pixel(b, view)
  if (from.x === to.x && from.y === to.y) return []
  return [{ type: 'line', from, to, color: LINE_GRAY, width: 2, dashed: true }]
}

/** The levels from "zero", where level 1 is "size" higher, between the times of two points. */
function levelShapes(zero: number, size: number, a: Point, b: Point, view: View): Shape[] {
  const left = Math.min(view.x(a.time), view.x(b.time))
  const right = Math.max(view.x(a.time), view.x(b.time))
  if (left === right) return []

  // Without a size, all levels are at the same price.
  const levels = (size === 0 ? LEVELS.slice(0, 1) : LEVELS)
    .map(([level, color]) => ({ level, color, price: zero + size * level }))
    .filter((l) => l.price > 0)
    .map((l) => ({ ...l, y: view.y(l.price) }))

  const fills: Shape[] = []
  const lines: Shape[] = []
  const labels: Shape[] = []
  // Cut off at the pane, because a fill can be much larger than the screen.
  const fillLeft = clamp(left, view.width)
  const fillRight = clamp(right, view.width)

  levels.forEach(({ level, color, price, y }, i) => {
    const lower = levels[i - 1]
    if (lower) {
      const from = clamp(lower.y, view.height)
      const to = clamp(y, view.height)
      if (from !== to && fillLeft !== fillRight) {
        fills.push({
          type: 'polygon',
          points: [{ x: fillLeft, y: from }, { x: fillRight, y: from }, { x: fillRight, y: to }, { x: fillLeft, y: to }],
          fill: fade(color, 0.2),
        })
      }
    }
    if (y < -MARGIN || y > view.height + MARGIN) return
    lines.push({ type: 'line', from: { x: left, y }, to: { x: right, y }, color, width: 2 })
    labels.push({
      type: 'label',
      at: { x: left - LABEL_GAP, y },
      lines: [`${String(level)} (${view.formatPrice(price)})`],
      color,
      align: 'right',
      side: 'middle',
    })
  })
  // The fills come first, so that they don't tint the lines.
  return [...fills, ...lines, ...labels]
}

const priceLabels = (points: Point[]) => points.map((p) => ({ price: p.price, color: BLUE }))

export const fibRetracement: Tool = {
  kind: 'fibRetracement',
  name: 'Fib retracement',
  shortcut: 'F',
  clicks: 2,
  icon: <path d="M3 5.5h17.2M3 11.5h22M3 17.5h22M7.8 23.5H25M22 7.3a1.8 1.8 0 100-3.6 1.8 1.8 0 000 3.6zM6 25.3a1.8 1.8 0 100-3.6 1.8 1.8 0 000 3.6z" />,
  shapes: ([a, b], view) =>
    a && b ? [...levelShapes(b.price, a.price - b.price, a, b, view), ...dashed(a, b, view)] : [],
  priceLabels,
}

export const fibExtension: Tool = {
  kind: 'fibExtension',
  name: 'Trend-based fib extension',
  clicks: 3,
  icon: <path d="M5.1 20.8L9.4 7.7M10.9 7.6l3.3 5.8M19 5.5h6M19 11h6M19 16.5h6M19 22h6M4.5 24.3a1.8 1.8 0 100-3.6 1.8 1.8 0 000 3.6zM10 7.8a1.8 1.8 0 100-3.6 1.8 1.8 0 000 3.6zM15 16.8a1.8 1.8 0 100-3.6 1.8 1.8 0 000 3.6z" />,
  shapes: ([a, b, c], view) => {
    if (!a || !b) return []
    if (!c) return dashed(a, b, view)
    return [...levelShapes(c.price, b.price - a.price, b, c, view), ...dashed(a, b, view), ...dashed(b, c, view)]
  },
  priceLabels,
}
