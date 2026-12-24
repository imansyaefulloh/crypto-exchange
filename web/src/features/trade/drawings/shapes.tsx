import { BLUE, RED, fade } from './colors'
import type { Pixel, Point, Tool, View } from './types'

const PURPLE = '#9c27b0'
/** The browser saves every point, so a long line must not have thousands. */
const MAX_POINTS = 500

const toPixel = (p: Point, view: View): Pixel => ({ x: view.x(p.time), y: view.y(p.price) })
const clamp = (value: number, min: number, max: number) => Math.min(Math.max(value, min), max)

/** From a point to the nearest place on a line between two others. */
function distance(p: Pixel, from: Pixel, to: Pixel) {
  const dx = to.x - from.x
  const dy = to.y - from.y
  const squared = dx * dx + dy * dy
  // The ends are the same place when the user draws a loop.
  const along = squared === 0 ? 0 : clamp(((p.x - from.x) * dx + (p.y - from.y) * dy) / squared, 0, 1)
  return Math.hypot(p.x - from.x - along * dx, p.y - from.y - along * dy)
}

/**
 * Ramer-Douglas-Peucker: the indexes of the points that are needed to stay
 * within the tolerance. With a list instead of recursion, which could go
 * thousands of levels deep.
 */
function neededPoints(pixels: Pixel[], tolerance: number) {
  const needed = new Set([0, pixels.length - 1])
  const todo: [number, number][] = [[0, pixels.length - 1]]
  for (let part = todo.pop(); part; part = todo.pop()) {
    const [first, last] = part
    const from = pixels[first]
    const to = pixels[last]
    if (!from || !to) continue
    let farthest = -1
    let max = tolerance
    for (let i = first + 1; i < last; i++) {
      const pixel = pixels[i]
      const d = pixel ? distance(pixel, from, to) : 0
      if (d > max) {
        max = d
        farthest = i
      }
    }
    if (farthest === -1) continue
    needed.add(farthest)
    todo.push([first, farthest], [farthest, last])
  }
  return needed
}

function simplify(points: Point[], view: View) {
  const pixels = points.map((p) => toPixel(p, view))
  let tolerance = 1
  let needed = neededPoints(pixels, tolerance)
  // A wild line loses its smallest details first.
  while (needed.size > MAX_POINTS) {
    tolerance *= 1.5
    needed = neededPoints(pixels, tolerance)
  }
  return points.filter((_, i) => needed.has(i))
}

const freehand = (color: string, width: number): Pick<Tool, 'clicks' | 'complete' | 'shapes'> => ({
  clicks: 'freehand',
  complete: simplify,
  shapes: (points, view) => {
    const pixels = points.map((p) => toPixel(p, view))
    const [first] = pixels
    if (!first) return []
    // A line without a length is invisible, so a dot is one pixel long.
    const dot = pixels.every((p) => p.x === first.x && p.y === first.y)
    return [{ type: 'path', points: dot ? [first, { x: first.x + 1, y: first.y }] : pixels, color, width }]
  },
})

export const brush: Tool = {
  kind: 'brush',
  name: 'Brush',
  icon: <path d="M23.5 4.5c-5 2-9.5 6-12 10l2.5 2.5c4-2.5 8-7.5 9.5-12.5zM11 15.5c-3-.5-4.5 1.5-4.5 4 0 1.5-1 2.5-2.5 3 4 1.5 9.5 0 9.5-4.5" />,
  ...freehand(BLUE, 2),
}

export const highlighter: Tool = {
  kind: 'highlighter',
  name: 'Highlighter',
  icon: <path d="M10 13.5l8.5-9 5 5-9 8.5zM10 13.5l-1.5 4 2 2 4-1.5M8.5 17.5l-3 3h4l1-1M4 24.5h20" />,
  ...freehand(fade(RED, 0.2), 20),
}

export const arrowMarker: Tool = {
  kind: 'arrowMarker',
  name: 'Arrow marker',
  clicks: 2,
  icon: <path d="M5 23l10-13.5-3.5-2.5L23 4.5l-1 12-3.5-3z" />,
  shapes: ([a, b], view) => {
    if (!a || !b) return []
    const start = toPixel(a, view)
    const tip = toPixel(b, view)
    const length = Math.hypot(tip.x - start.x, tip.y - start.y)
    if (length === 0) return []

    const size = clamp(length * 0.3, 12, 40)
    const neck = length - Math.min(size, length)
    const ux = (tip.x - start.x) / length
    const uy = (tip.y - start.y) / length
    /** So many pixels from the start towards the tip, and to the side. */
    const at = (along: number, side: number): Pixel => ({
      x: start.x + ux * along - uy * side,
      y: start.y + uy * along + ux * side,
    })
    return [
      {
        type: 'polygon',
        points: [at(0, 1), at(neck, size / 5), at(neck, size / 2), tip, at(neck, -size / 2), at(neck, -size / 5), at(0, -1)],
        fill: BLUE,
      },
    ]
  },
  priceLabels: (points) => points.map((p) => ({ price: p.price, color: BLUE })),
}

/**
 * What the handles of a rectangle move, clockwise from the first point: the time
 * and the price of point 0 or 1. They stay with their point, so nothing
 * changes when the corners cross.
 */
const HANDLES: { time?: 0 | 1; price?: 0 | 1 }[] = [
  { time: 0, price: 0 },
  { price: 0 },
  { time: 1, price: 0 },
  { time: 1 },
  { time: 1, price: 1 },
  { price: 1 },
  { time: 0, price: 1 },
  { time: 0 },
]

export const rectangle: Tool = {
  kind: 'rectangle',
  name: 'Rectangle',
  clicks: 2,
  icon: <path d="M8.5 6.5h11M8.5 21.5h11M6.5 8.5v11M21.5 8.5v11M4.5 4.5h4v4h-4zM19.5 4.5h4v4h-4zM4.5 19.5h4v4h-4zM19.5 19.5h4v4h-4z" />,
  shapes: ([a, b], view) => {
    if (!a || !b) return []
    const from = toPixel(a, view)
    const to = toPixel(b, view)
    return [
      {
        type: 'polygon',
        points: [from, { x: to.x, y: from.y }, to, { x: from.x, y: to.y }],
        fill: fade(PURPLE, 0.2),
        stroke: PURPLE,
        width: 2,
      },
    ]
  },
  handles: (points, view) => {
    const pixels = points.map((p) => toPixel(p, view))
    const [from, to] = pixels
    if (!from || !to) return pixels
    const corners = [from, to] as const
    return HANDLES.map(({ time, price }) => ({
      x: time === undefined ? (from.x + to.x) / 2 : corners[time].x,
      y: price === undefined ? (from.y + to.y) / 2 : corners[price].y,
    }))
  },
  drag: (points, index, to) => {
    const handle = HANDLES[index]
    return points.map((p, i) => ({
      time: handle?.time === i ? to.time : p.time,
      price: handle?.price === i ? to.price : p.price,
    }))
  },
  priceLabels: (points) => points.map((p) => ({ price: p.price, color: PURPLE })),
}
