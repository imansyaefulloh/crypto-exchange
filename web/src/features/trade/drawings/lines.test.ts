import { expect, test } from 'vitest'
import { BLUE, fade } from './colors'
import { horizontalLine, horizontalRay, parallelChannel, trendline, verticalLine } from './lines'
import { IDLE, shapesOf, testView } from './testView'
import type { Point } from './types'

const view = testView()
const DRAFTING = { selected: false, drafting: true }

test('a trendline connects its two points', () => {
  expect(shapesOf(trendline, [{ time: 10, price: 100 }, { time: 50, price: 200 }], 'line')).toEqual([
    { type: 'line', from: { x: 10, y: 400 }, to: { x: 50, y: 300 }, color: BLUE },
  ])
  expect(shapesOf(trendline, [{ time: 10, price: 100 }], 'line')).toEqual([])
})

test('the one-click lines have a name, a shortcut and one click', () => {
  expect([horizontalLine, horizontalRay, verticalLine].map((t) => [t.name, t.shortcut, t.clicks])).toEqual([
    ['Horizontal line', 'H', 1],
    ['Horizontal ray', 'J', 1],
    ['Vertical line', 'V', 1],
  ])
})

test.each([100, -50, 900])('a horizontal line crosses the whole pane with its point at time %i', (time) => {
  expect(horizontalLine.shapes([{ time, price: 100 }], view, IDLE)).toEqual([
    { type: 'line', from: { x: 0, y: 400 }, to: { x: 600, y: 400 }, color: BLUE },
  ])
})

test('the handle of a horizontal line is always within the width of the pane', () => {
  expect(horizontalLine.handles?.([{ time: 100, price: 100 }], view)).toEqual([{ x: 100, y: 400 }])
  expect(horizontalLine.handles?.([{ time: -50, price: 100 }], view)).toEqual([{ x: 300, y: 400 }])
  expect(horizontalLine.handles?.([{ time: 900, price: 100 }], view)).toEqual([{ x: 300, y: 400 }])
})

test('a horizontal ray goes from its point to the right edge', () => {
  expect(horizontalRay.shapes([{ time: 100, price: 100 }], view, IDLE)).toEqual([
    { type: 'line', from: { x: 100, y: 400 }, to: { x: 600, y: 400 }, color: BLUE },
  ])
  expect(shapesOf(horizontalRay, [{ time: -50, price: 100 }], 'line')[0]?.from.x).toBe(-50)
  expect(horizontalRay.shapes([{ time: 601, price: 100 }], view, IDLE)).toEqual([])
})

test('horizontal lines always mark their price, a vertical line never does', () => {
  const points = [{ time: 100, price: 150 }]
  expect(horizontalLine.priceLabels?.(points, IDLE)).toEqual([{ price: 150, color: BLUE, always: true }])
  expect(horizontalRay.priceLabels?.(points, IDLE)).toEqual([{ price: 150, color: BLUE, always: true }])
  expect(verticalLine.priceLabels).toBeUndefined()
})

test('a vertical line goes from top to bottom, with its handle in the middle', () => {
  const points = [{ time: 100, price: 9000 }]
  expect(verticalLine.shapes(points, view, IDLE)).toEqual([
    { type: 'line', from: { x: 100, y: 0 }, to: { x: 100, y: 500 }, color: BLUE },
  ])
  expect(verticalLine.handles?.(points, view)).toEqual([{ x: 100, y: 250 }])
})

test('dragging a vertical line changes only its time', () => {
  expect(verticalLine.drag?.([{ time: 100, price: 9000 }], 0, { time: 140, price: 250 }, view)).toEqual([{ time: 140, price: 9000 }])
})

const A = { time: 100, price: 100 }
const B = { time: 200, price: 150 }
/** 40 above the base line, which is at 125 there. */
const C = { time: 150, price: 165 }
const SAVED = [A, B, { time: 100, price: 140 }]

const complete = (points: Point[]) => parallelChannel.complete?.(points, view) ?? []
const drag = (points: Point[], index: number, to: Point) => parallelChannel.drag?.(points, index, to, view) ?? []

test('a channel takes three clicks and has no shortcut', () => {
  expect([parallelChannel.name, parallelChannel.clicks, parallelChannel.shortcut]).toEqual(['Parallel channel', 3, undefined])
})

test('a channel grows with the clicks', () => {
  expect(parallelChannel.shapes([A], view, DRAFTING)).toEqual([])
  expect(parallelChannel.shapes([A, B], view, DRAFTING)).toEqual([
    { type: 'line', from: { x: 100, y: 400 }, to: { x: 200, y: 350 }, color: BLUE },
  ])
  expect(parallelChannel.handles?.([A, B], view)).toEqual([{ x: 100, y: 400 }, { x: 200, y: 350 }])
})

test('the second line of a channel passes through the third click', () => {
  const shapes = parallelChannel.shapes([A, B, C], view, DRAFTING)
  expect(shapes).toEqual([
    {
      type: 'polygon',
      points: [{ x: 100, y: 400 }, { x: 200, y: 350 }, { x: 200, y: 310 }, { x: 100, y: 360 }],
      fill: fade(BLUE, 0.12),
    },
    { type: 'line', from: { x: 100, y: 380 }, to: { x: 200, y: 330 }, color: BLUE, width: 1, dashed: true },
    { type: 'line', from: { x: 100, y: 400 }, to: { x: 200, y: 350 }, color: BLUE },
    { type: 'line', from: { x: 100, y: 360 }, to: { x: 200, y: 310 }, color: BLUE },
  ])
  // Saving it doesn't move anything.
  expect(complete([A, B, C])).toEqual(SAVED)
  expect(parallelChannel.shapes(SAVED, view, IDLE)).toEqual(shapes)
})

test('a channel also works from right to left, below its base line, and with a click beside it', () => {
  expect(complete([B, A, C])).toEqual([B, A, { time: 200, price: 190 }])
  expect(complete([A, B, { time: 300, price: 180 }])).toEqual([A, B, { time: 100, price: 80 }])
})

test('a channel outside of the pane keeps its real place', () => {
  const lines = shapesOf(parallelChannel, [{ time: -100, price: -50 }, { time: 900, price: 950 }, { time: -100, price: 0 }], 'line')
  expect(lines[1]).toMatchObject({ from: { x: -100, y: 550 }, to: { x: 900, y: -450 } })
  expect(lines[2]).toMatchObject({ from: { x: -100, y: 500 }, to: { x: 900, y: -500 } })
})

test('a channel has a handle at each end of both lines', () => {
  expect(parallelChannel.handles?.(SAVED, view)).toEqual([
    { x: 100, y: 400 }, { x: 200, y: 350 }, { x: 100, y: 360 }, { x: 200, y: 310 },
  ])
  expect(parallelChannel.priceLabels?.(SAVED, IDLE).map((l) => l.price)).toEqual([100, 150, 140, 190])
})

test('dragging the base line of a channel keeps its distance', () => {
  expect(drag(SAVED, 0, { time: 120, price: 70 })).toEqual([{ time: 120, price: 70 }, B, { time: 120, price: 110 }])
  expect(drag(SAVED, 1, { time: 50, price: 70 })).toEqual([A, { time: 50, price: 70 }, SAVED[2]])
})

test('dragging the parallel line of a channel changes only the distance', () => {
  // The time of the pointer doesn't matter.
  expect(drag(SAVED, 2, { time: 170, price: 110 })).toEqual([A, B, { time: 100, price: 110 }])
  expect(drag(SAVED, 3, { time: 170, price: 130 })).toEqual([A, B, { time: 100, price: 80 }])
})

test('a channel with both points at the same time has only finite numbers', () => {
  const up = { time: 100, price: 200 }
  for (const [a, b, c] of [[A, up, C], [A, A, A], [A, A, C]] as const) {
    const saved = complete([a, b, c])
    const results = [
      saved,
      parallelChannel.shapes([a, b, c], view, DRAFTING),
      parallelChannel.shapes(saved, view, IDLE),
      parallelChannel.handles?.(saved, view),
      parallelChannel.priceLabels?.(saved, IDLE),
      ...[0, 1, 2, 3].map((i) => drag(saved, i, C)),
    ]
    // JSON writes NaN and Infinity as null.
    expect(JSON.stringify(results)).not.toContain('null')
  }
  // The distance survives while an end passes the other one.
  const vertical = drag(SAVED, 1, up)
  expect(drag(vertical, 1, B)).toEqual(SAVED)
})
