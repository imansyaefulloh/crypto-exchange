import { expect, test } from 'vitest'
import { BLUE, RED, fade } from './colors'
import { arrowMarker, brush, highlighter, rectangle } from './shapes'
import { IDLE, shapesOf, testView } from './testView'
import type { Pixel, Point } from './types'

/** Fails the test when there is nothing. */
function must<T>(value: T | undefined): T {
  if (value === undefined) throw new Error('nothing there')
  return value
}

const view = testView()
const BRUSHES = [brush, highlighter]

test('brushes draw a path through all points', () => {
  const points = [{ time: 10, price: 100 }, { time: 20, price: 150 }, { time: 5, price: 90 }]
  const path = [{ x: 10, y: 400 }, { x: 20, y: 350 }, { x: 5, y: 410 }]
  expect(brush.shapes(points, view, IDLE)).toEqual([{ type: 'path', points: path, color: BLUE, width: 2 }])
  expect(highlighter.shapes(points, view, IDLE)).toEqual([{ type: 'path', points: path, color: fade(RED, 0.2), width: 20 }])
})

test.each(BRUSHES)('a click with $kind stays visible', (tool) => {
  const p = { time: 10, price: 100 }
  const dot = [{ x: 10, y: 400 }, { x: 11, y: 400 }]
  expect(shapesOf(tool, [p], 'path')[0]?.points).toEqual(dot)
  expect(shapesOf(tool, [p, p], 'path')[0]?.points).toEqual(dot)
  expect(tool.complete?.([p], view)).toEqual([p])
  expect(tool.shapes([], view, IDLE)).toEqual([])
})

test.each(BRUSHES)('$kind saves only the points that matter', (tool) => {
  const straight = Array.from({ length: 100 }, (_, i) => ({ time: i, price: 100 + (i % 2) * 0.5 }))
  expect(tool.complete?.(straight, view)).toEqual([straight[0], straight[99]])

  const corner = [...straight.slice(0, 51), ...Array.from({ length: 50 }, (_, i) => ({ time: 50, price: 101 + i }))]
  const saved = tool.complete?.(corner, view) ?? []
  expect(saved).toHaveLength(3)
  expect(Math.abs(must(saved[1]).time - 50)).toBeLessThanOrEqual(1)
})

test('the simplified line is measured in pixels', () => {
  const points = [{ time: 0, price: 100 }, { time: 50, price: 100.5 }, { time: 100, price: 100 }]
  expect(brush.complete?.(points, view)).toHaveLength(2)
  expect(brush.complete?.(points, testView({ y: (price) => -100 * price }))).toHaveLength(3)
})

test('a loop that ends where it began keeps its shape', () => {
  const loop = Array.from({ length: 101 }, (_, i) => ({
    time: 100 + 50 * Math.cos((i / 50) * Math.PI),
    price: 100 + 50 * Math.sin((i / 50) * Math.PI),
  }))
  loop[100] = must(loop[0])
  expect(brush.complete?.(loop, view).length).toBeGreaterThan(8)
})

test.each(BRUSHES)('$kind saves at most 500 of 5,000 wild points', (tool) => {
  const wild: Point[] = Array.from({ length: 5000 }, (_, i) => ({ time: i, price: i % 2 ? 100 + (i % 97) : 300 }))
  const saved = tool.complete?.(wild, view) ?? []
  expect(saved.length).toBeLessThanOrEqual(500)
  expect(saved.length).toBeGreaterThan(2)
  expect(saved[0]).toBe(wild[0])
  expect(saved.at(-1)).toBe(wild[4999])
})

const arrow = (a: Point, b: Point) => must(shapesOf(arrowMarker, [a, b], 'polygon')[0])
const spread = (pixels: Pixel[]) => Math.max(...pixels.map((p) => p.y)) - Math.min(...pixels.map((p) => p.y))

test('an arrow grows towards a head with its tip at the second point', () => {
  const { points, fill } = arrow({ time: 100, price: 100 }, { time: 200, price: 100 })
  expect(fill).toBe(BLUE)
  expect(points).toHaveLength(7)
  const [start, neck, barb, tip, barb2, neck2, start2] = points as [Pixel, Pixel, Pixel, Pixel, Pixel, Pixel, Pixel]
  expect(tip).toEqual({ x: 200, y: 400 })
  expect(start.x).toBeCloseTo(100)
  expect(neck.x).toBeCloseTo(barb.x)
  expect(spread([start, start2])).toBeLessThan(spread([neck, neck2]))
  expect(spread([neck, neck2])).toBeLessThan(spread([barb, barb2]))
})

test('the head follows the length, within limits', () => {
  const head = (length: number) => spread(arrow({ time: 0, price: 100 }, { time: length, price: 100 }).points)
  expect(head(20)).toBeCloseTo(12)
  expect(head(100)).toBeGreaterThan(12)
  expect(head(100)).toBeLessThan(40)
  expect(head(1000)).toBeCloseTo(40)
})

test('a short or reversed arrow stays between its points', () => {
  for (const time of [105, 95, 0]) {
    const { points } = arrow({ time: 100, price: 100 }, { time, price: 100 })
    for (const p of points) {
      expect(p.x).toBeGreaterThanOrEqual(Math.min(100, time) - 0.001)
      expect(p.x).toBeLessThanOrEqual(Math.max(100, time) + 0.001)
    }
    expect(points[3]).toEqual({ x: time, y: 400 })
  }
})

test('an arrow without a length draws nothing', () => {
  const p = { time: 100, price: 100 }
  expect(arrowMarker.shapes([p, p], view, IDLE)).toEqual([])
  expect(arrowMarker.shapes([p], view, IDLE)).toEqual([])
})

const a = { time: 100, price: 100 }
const b = { time: 200, price: 150 }

test('a rectangle connects opposite corners', () => {
  expect(rectangle.shapes([a, b], view, IDLE)).toEqual([
    {
      type: 'polygon',
      points: [{ x: 100, y: 400 }, { x: 200, y: 400 }, { x: 200, y: 350 }, { x: 100, y: 350 }],
      fill: fade('#9c27b0', 0.2),
      stroke: '#9c27b0',
      width: 2,
    },
  ])
  expect(rectangle.shapes([a], view, IDLE)).toEqual([])
})

test('a rectangle has handles at its corners and the middles of its edges', () => {
  const handles = rectangle.handles?.([a, b], view)
  expect(handles).toHaveLength(8)
  for (const x of [100, 150, 200]) {
    for (const y of [350, 375, 400]) {
      if (x !== 150 || y !== 375) expect(handles).toContainEqual({ x, y })
    }
  }
  expect(rectangle.handles?.([a], view)).toEqual([{ x: 100, y: 400 }])
})

// To a place across the other corners, and with the points in every order.
test.each([
  [a, b],
  [b, a],
  [{ time: 100, price: 150 }, { time: 200, price: 100 }],
])('every handle of a rectangle follows the pointer', (first, second) => {
  const start = [first, second]
  const to = { time: 330, price: 270 }
  const handles = rectangle.handles?.(start, view) ?? []
  handles.forEach((handle, i) => {
    const moved = rectangle.drag?.(start, i, to, view) ?? []
    expect(moved).toHaveLength(2)
    const now = rectangle.handles?.(moved, view)[i]
    const middleX = handle.x === 150
    const middleY = handle.y === 375
    // The middle of an edge moves in one direction only.
    expect(now).toEqual({ x: middleX ? 150 : 330, y: middleY ? 375 : 230 })

    // Back again, although the corners have crossed.
    const back = rectangle.drag?.(moved, i, { time: handle.x, price: 500 - handle.y }, view)
    expect(back).toEqual(start)
  })
  expect(start).toEqual([first, second])
})

test('arrows and rectangles mark their prices, brushes do not', () => {
  expect(arrowMarker.priceLabels?.([a, b], IDLE)).toEqual([{ price: 100, color: BLUE }, { price: 150, color: BLUE }])
  expect(rectangle.priceLabels?.([a, b], IDLE)).toEqual([{ price: 100, color: '#9c27b0' }, { price: 150, color: '#9c27b0' }])
  expect(brush.priceLabels).toBeUndefined()
  expect(highlighter.priceLabels).toBeUndefined()
})
