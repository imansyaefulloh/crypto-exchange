import { expect, test } from 'vitest'
import { BLUE } from './colors'
import { fibExtension, fibRetracement } from './fib'
import { IDLE, shapesOf, testView } from './testView'
import type { Point, Tool } from './types'

const at = (time: number, price: number): Point => ({ time, price })
// Tall enough to show every level. y(100) is still 400.
const tall = testView({ height: 5000, y: (price) => 5000 - price })

const levelLines = (tool: Tool, points: Point[], view = tall) => shapesOf(tool, points, 'line', view).filter((l) => !l.dashed)
const dashedLines = (tool: Tool, points: Point[], view = tall) => shapesOf(tool, points, 'line', view).filter((l) => l.dashed)
const texts = (tool: Tool, points: Point[], view = tall) => shapesOf(tool, points, 'label', view).map((l) => l.lines[0])

test('a retracement of a fall has level 0 at the second point and level 1 at the first', () => {
  const points = [at(100, 2000), at(300, 1000)]
  expect(texts(fibRetracement, points)).toEqual([
    '0 (1000.0)', '0.236 (1236.0)', '0.382 (1382.0)', '0.5 (1500.0)', '0.618 (1618.0)', '0.786 (1786.0)',
    '1 (2000.0)', '1.618 (2618.0)', '2.618 (3618.0)', '3.618 (4618.0)',
    // 4.236 is at 5236, above the pane.
  ])
  const lines = levelLines(fibRetracement, points)
  expect(lines[0]).toEqual({ type: 'line', from: { x: 100, y: 4000 }, to: { x: 300, y: 4000 }, color: '#787b86', width: 2 })
  expect(lines.map((l) => l.color)).toEqual([
    '#787b86', '#f23645', '#ff9800', '#4caf50', '#089981', '#00bcd4', '#787b86', '#2962ff', '#f23645', '#9c27b0',
  ])
})

test('the last level is pink', () => {
  const points = [at(100, 1100), at(300, 1000)]
  expect(levelLines(fibRetracement, points).at(-1)?.color).toBe('#e91e63')
  expect(texts(fibRetracement, points).at(-1)).toBe('4.236 (1423.6)')
})

test('a retracement of a rise goes down, without prices of 0 or less', () => {
  // Level 1.618 would be at -218.
  expect(texts(fibRetracement, [at(100, 400), at(300, 1400)])).toEqual([
    '0 (1400.0)', '0.236 (1164.0)', '0.382 (1018.0)', '0.5 (900.0)', '0.618 (782.0)', '0.786 (614.0)', '1 (400.0)',
  ])
  // Exactly 0 is left out too.
  expect(texts(fibRetracement, [at(100, 500), at(300, 1000)]).at(-1)).toBe('1.618 (191.0)')
  expect(texts(fibExtension, [at(100, 1500), at(200, 1000), at(300, 500)]).at(-1)).toBe('0.786 (107.0)')
})

test('labels end left of the lines, in the color of their level', () => {
  expect(shapesOf(fibRetracement, [at(100, 2000), at(300, 1000)], 'label', tall)[1]).toEqual({
    type: 'label', at: { x: 94, y: 3764 }, lines: ['0.236 (1236.0)'], color: '#f23645', align: 'right', side: 'middle',
  })
})

test('a fill lies between neighbouring levels, in the color of the higher one', () => {
  const fills = shapesOf(fibRetracement, [at(100, 1100), at(300, 1000)], 'polygon', tall)
  expect(fills).toHaveLength(10)
  expect(fills[2]).toEqual({
    type: 'polygon',
    points: [{ x: 100, y: 3961.8 }, { x: 300, y: 3961.8 }, { x: 300, y: 3950 }, { x: 100, y: 3950 }],
    fill: '#4caf5033',
  })
})

test('fills are cut off at the pane, but lines keep their ends', () => {
  const points = [at(-1000, 400), at(9000, 100)]
  const view = testView()
  const fills = shapesOf(fibRetracement, points, 'polygon', view)
  // The one from level 1 to 1.618 is the last that is partly visible.
  expect(fills.at(-1)?.points).toEqual([{ x: 0, y: 100 }, { x: 600, y: 100 }, { x: 600, y: 0 }, { x: 0, y: 0 }])
  const lines = levelLines(fibRetracement, points, view)
  expect(lines).toHaveLength(7)
  expect([lines[0]?.from.x, lines[0]?.to.x]).toEqual([-1000, 9000])
})

test('a fill covers the pane when both of its levels are outside', () => {
  // Level 1 is below the pane and level 1.618 above it.
  const view = testView({ y: (price) => 20_000 - price })
  const fills = shapesOf(fibRetracement, [at(100, 19_000), at(300, 9000)], 'polygon', view)
  expect(fills.map((f) => f.points)).toEqual([[{ x: 100, y: 500 }, { x: 300, y: 500 }, { x: 300, y: 0 }, { x: 100, y: 0 }]])
})

test('nothing is filled when the drawing is left or right of the pane', () => {
  expect(shapesOf(fibRetracement, [at(700, 200), at(900, 100)], 'polygon')).toEqual([])
  expect(shapesOf(fibRetracement, [at(-300, 200), at(-100, 100)], 'polygon')).toEqual([])
})

test('a dashed line connects the points of a retracement', () => {
  expect(dashedLines(fibRetracement, [at(100, 2000), at(300, 1000)])).toEqual([
    { type: 'line', from: { x: 100, y: 3000 }, to: { x: 300, y: 4000 }, color: '#787b86', width: 2, dashed: true },
  ])
})

test('points in the reversed time order keep the same lines and labels', () => {
  const lines = levelLines(fibRetracement, [at(300, 2000), at(100, 1000)])
  expect(lines[0]).toMatchObject({ from: { x: 100, y: 4000 }, to: { x: 300, y: 4000 } })
  expect(shapesOf(fibRetracement, [at(300, 2000), at(100, 1000)], 'label', tall)[0]?.at).toEqual({ x: 94, y: 4000 })
  expect(levelLines(fibExtension, [at(500, 1000), at(400, 1500), at(200, 1200)])[0]).toMatchObject({ from: { x: 200 }, to: { x: 400 } })
})

test('an extension upwards starts at the third point, between the second and the third', () => {
  const points = [at(100, 1000), at(200, 1500), at(400, 1200)]
  expect(texts(fibExtension, points)).toEqual([
    '0 (1200.0)', '0.236 (1318.0)', '0.382 (1391.0)', '0.5 (1450.0)', '0.618 (1509.0)', '0.786 (1593.0)',
    '1 (1700.0)', '1.618 (2009.0)', '2.618 (2509.0)', '3.618 (3009.0)', '4.236 (3318.0)',
  ])
  expect(levelLines(fibExtension, points)[0]).toMatchObject({ from: { x: 200, y: 3800 }, to: { x: 400, y: 3800 } })
  expect(dashedLines(fibExtension, points).map((l) => [l.from, l.to])).toEqual([
    [{ x: 100, y: 4000 }, { x: 200, y: 3500 }],
    [{ x: 200, y: 3500 }, { x: 400, y: 3800 }],
  ])
})

test('an extension downwards goes down', () => {
  expect(texts(fibExtension, [at(100, 1500), at(200, 1400), at(300, 1450)]).slice(0, 2)).toEqual(['0 (1450.0)', '0.236 (1426.4)'])
})

test('drafting shows only what is known', () => {
  const drafting = { ...IDLE, drafting: true }
  expect(fibRetracement.shapes([at(100, 100)], tall, drafting)).toEqual([])
  expect(fibExtension.shapes([at(100, 100)], tall, drafting)).toEqual([])
  expect(fibExtension.shapes([at(100, 100), at(200, 200)], tall, drafting)).toEqual([
    { type: 'line', from: { x: 100, y: 4900 }, to: { x: 200, y: 4800 }, color: '#787b86', width: 2, dashed: true },
  ])
})

test('equal prices give one line and one label', () => {
  for (const [tool, points] of [
    [fibRetracement, [at(100, 300), at(200, 300)]],
    [fibExtension, [at(50, 200), at(100, 200), at(200, 300)]],
  ] as const) {
    expect(levelLines(tool, [...points])).toHaveLength(1)
    expect(texts(tool, [...points])).toEqual(['0 (300.0)'])
    expect(shapesOf(tool, [...points], 'polygon', tall)).toEqual([])
  }
})

test('equal times leave only the dashed lines', () => {
  expect(fibRetracement.shapes([at(100, 200), at(100, 300)], tall, IDLE)).toEqual(dashedLines(fibRetracement, [at(100, 200), at(100, 300)]))
  expect(dashedLines(fibRetracement, [at(100, 200), at(100, 300)])).toHaveLength(1)
  const points = [at(50, 100), at(100, 200), at(100, 300)]
  expect(fibExtension.shapes(points, tall, IDLE)).toEqual(dashedLines(fibExtension, points))
  expect(dashedLines(fibExtension, points)).toHaveLength(2)
  // The second click has not moved away from the first yet.
  expect(fibRetracement.shapes([at(100, 200), at(100, 200)], tall, IDLE)).toEqual([])
})

test('the price axis marks the points', () => {
  const points = [at(1, 10), at(2, 20), at(3, 30)]
  expect(fibExtension.priceLabels?.(points, IDLE)).toEqual([10, 20, 30].map((price) => ({ price, color: BLUE })))
  expect(fibRetracement.priceLabels?.(points.slice(0, 2), IDLE)).toEqual([10, 20].map((price) => ({ price, color: BLUE })))
})

test('names, clicks and shortcuts', () => {
  expect([fibRetracement.name, fibRetracement.clicks, fibRetracement.shortcut]).toEqual(['Fib retracement', 2, 'F'])
  expect([fibExtension.name, fibExtension.clicks, fibExtension.shortcut]).toEqual(['Trend-based fib extension', 3, undefined])
})
