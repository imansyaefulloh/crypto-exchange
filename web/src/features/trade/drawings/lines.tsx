import { BLUE, fade } from './colors'
import type { Pixel, Point, Tool, View } from './types'

const pixel = (p: Point, view: View): Pixel => ({ x: view.x(p.time), y: view.y(p.price) })

export const trendline: Tool = {
  kind: 'trendline',
  name: 'Trendline',
  shortcut: 'T',
  clicks: 2,
  icon: <path d="M7.5 20.5l13-13M6 23.5a1.8 1.8 0 100-3.6 1.8 1.8 0 000 3.6zM22 8.1a1.8 1.8 0 100-3.6 1.8 1.8 0 000 3.6z" />,
  shapes: ([a, b], view) =>
    a && b ? [{ type: 'line', from: { x: view.x(a.time), y: view.y(a.price) }, to: { x: view.x(b.time), y: view.y(b.price) }, color: BLUE }] : [],
  priceLabels: (points) => points.map((p) => ({ price: p.price, color: BLUE })),
}

export const horizontalLine: Tool = {
  kind: 'horizontalLine',
  name: 'Horizontal line',
  shortcut: 'H',
  clicks: 1,
  icon: <path d="M3.5 14h8.2M16.3 14h8.2M14 16.3a2.3 2.3 0 100-4.6 2.3 2.3 0 000 4.6z" />,
  shapes: ([a], view) => {
    if (!a) return []
    const y = view.y(a.price)
    return [{ type: 'line', from: { x: 0, y }, to: { x: view.width, y }, color: BLUE }]
  },
  // The line is always in sight, so its handle should be too.
  handles: (points, view) =>
    points.map((p) => {
      const { x, y } = pixel(p, view)
      return { x: x >= 0 && x <= view.width ? x : view.width / 2, y }
    }),
  priceLabels: (points) => points.map((p) => ({ price: p.price, color: BLUE, always: true })),
}

export const horizontalRay: Tool = {
  kind: 'horizontalRay',
  name: 'Horizontal ray',
  shortcut: 'J',
  clicks: 1,
  icon: <path d="M8.3 14h16.2M6 16.3a2.3 2.3 0 100-4.6 2.3 2.3 0 000 4.6z" />,
  shapes: ([a], view) => {
    if (!a) return []
    const from = pixel(a, view)
    return from.x > view.width ? [] : [{ type: 'line', from, to: { x: view.width, y: from.y }, color: BLUE }]
  },
  priceLabels: (points) => points.map((p) => ({ price: p.price, color: BLUE, always: true })),
}

export const verticalLine: Tool = {
  kind: 'verticalLine',
  name: 'Vertical line',
  shortcut: 'V',
  clicks: 1,
  icon: <path d="M14 3.5v8.2M14 16.3v8.2M14 16.3a2.3 2.3 0 100-4.6 2.3 2.3 0 000 4.6z" />,
  shapes: ([a], view) => {
    if (!a) return []
    const x = view.x(a.time)
    return [{ type: 'line', from: { x, y: 0 }, to: { x, y: view.height }, color: BLUE }]
  },
  handles: (points, view) => points.map((p) => ({ x: view.x(p.time), y: view.height / 2 })),
  // The handle isn't at the price of the point, so only the time counts.
  drag: (points, _, to) => points.map((p) => ({ ...p, time: to.time })),
}

/** How far the parallel line through c is above the base line, in price. */
function distance(a: Point, b: Point, c: Point) {
  // A vertical base line has no slope. Saved points don't need one, because c is at the time of a.
  const slope = a.time === b.time ? 0 : (b.price - a.price) / (b.time - a.time)
  return c.price - a.price - slope * (c.time - a.time)
}

const raise = (p: Point, by: number): Point => ({ time: p.time, price: p.price + by })

/** Both ends of the base line, then both ends of the parallel line once there is a third point. */
function corners([a, b, c]: Point[]) {
  if (!a || !b || !c) return null
  const by = distance(a, b, c)
  return [a, b, raise(a, by), raise(b, by)] as const
}

export const parallelChannel: Tool = {
  kind: 'parallelChannel',
  name: 'Parallel channel',
  clicks: 3,
  icon: (
    <>
      <path d="M4 15.5l15-10M9 22.5l15-10" />
      <path d="M6.5 19l15-10" strokeDasharray="2 2.5" />
    </>
  ),
  // The third point becomes the start of the parallel line. Its height above
  // the first one is then the distance, whatever the slope is.
  complete: (points) => {
    const ends = corners(points)
    return ends ? ends.slice(0, 3) : points
  },
  shapes: (points, view) => {
    const [a, b] = points
    if (!a || !b) return []
    const from = pixel(a, view)
    const to = pixel(b, view)
    const ends = corners(points)
    if (!ends) return [{ type: 'line', from, to, color: BLUE }]
    const from2 = pixel(ends[2], view)
    const to2 = pixel(ends[3], view)
    return [
      { type: 'polygon', points: [from, to, to2, from2], fill: fade(BLUE, 0.12) },
      {
        type: 'line',
        from: { x: from.x, y: (from.y + from2.y) / 2 },
        to: { x: to.x, y: (to.y + to2.y) / 2 },
        color: BLUE,
        width: 1,
        dashed: true,
      },
      { type: 'line', from, to, color: BLUE },
      { type: 'line', from: from2, to: to2, color: BLUE },
    ]
  },
  handles: (points, view) => (corners(points) ?? points).map((p) => pixel(p, view)),
  drag: (points, index, to) => {
    const [a, b, c] = points
    if (!a || !b || !c) return points
    const by = distance(a, b, c)
    if (index === 0) return [to, b, raise(to, by)]
    if (index === 1) return [a, to, raise(a, by)]
    // The handle follows the pointer up and down, and stays at its own time.
    return [a, b, raise(a, to.price - (index === 2 ? a : b).price)]
  },
  priceLabels: (points) => (corners(points) ?? points).map((p) => ({ price: p.price, color: BLUE })),
}
