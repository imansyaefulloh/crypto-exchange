import { expect, test } from 'vitest'
import { BLUE, RED, WHITE, fade } from './colors'
import { datePriceRange, dateRange, measure, priceRange } from './measure'
import { IDLE, shapesOf, testView } from './testView'
import type { Bar, Point, Tool, View } from './types'

/** Fails the test when there is nothing. */
function must<T>(value: T | undefined): T {
  if (value === undefined) throw new Error('nothing there')
  return value
}

const a = { time: 100, price: 100 }
const b = { time: 200, price: 150 }
const lower = { time: 200, price: 50 }
const ALL = [priceRange, dateRange, datePriceRange, measure]

const lines = (tool: Tool, points: Point[], view?: View) => must(shapesOf(tool, points, 'label', view)[0]).lines
const arrows = (tool: Tool, points: Point[]) => shapesOf(tool, points, 'line').filter((l) => l.arrow)
const edges = (tool: Tool, points: Point[]) => shapesOf(tool, points, 'line').filter((l) => !l.arrow)

const MINUTE = 60
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

test.each(ALL)('$kind fills the area between its points', (tool) => {
  const area = must(shapesOf(tool, [a, b], 'polygon')[0])
  expect(area.fill).toBe(fade(BLUE, 0.2))
  expect(area.points).toEqual([{ x: 100, y: 400 }, { x: 200, y: 400 }, { x: 200, y: 350 }, { x: 100, y: 350 }])
})

test('a price range has a line at both prices and an arrow from the first to the second', () => {
  expect(edges(priceRange, [a, b])).toMatchObject([
    { from: { x: 100, y: 400 }, to: { x: 200, y: 400 }, color: BLUE },
    { from: { x: 100, y: 350 }, to: { x: 200, y: 350 }, color: BLUE },
  ])
  expect(arrows(priceRange, [a, b])).toMatchObject([{ from: { x: 150, y: 400 }, to: { x: 150, y: 350 }, color: BLUE }])
  expect(arrows(priceRange, [b, a])).toMatchObject([{ from: { x: 150, y: 350 }, to: { x: 150, y: 400 } }])
})

test('a date range has a line at both times and an arrow from the first to the second', () => {
  expect(edges(dateRange, [a, b])).toMatchObject([
    { from: { x: 100, y: 400 }, to: { x: 100, y: 350 } },
    { from: { x: 200, y: 400 }, to: { x: 200, y: 350 } },
  ])
  expect(arrows(dateRange, [a, b])).toMatchObject([{ from: { x: 100, y: 375 }, to: { x: 200, y: 375 } }])
  expect(arrows(dateRange, [b, a])).toMatchObject([{ from: { x: 200, y: 375 }, to: { x: 100, y: 375 } }])
})

test.each([datePriceRange, measure])('$kind has both arrows', (tool) => {
  expect(arrows(tool, [a, b])).toMatchObject([
    { from: { x: 150, y: 400 }, to: { x: 150, y: 350 } },
    { from: { x: 100, y: 375 }, to: { x: 200, y: 375 } },
  ])
})

test('arrows shorter than 8 pixels are left out', () => {
  expect(arrows(datePriceRange, [a, { time: 107, price: 107 }])).toEqual([])
  expect(arrows(datePriceRange, [a, { time: 108, price: 92 }])).toHaveLength(2)
})

test.each(ALL)('the label of $kind is above a rise and below a fall', (tool) => {
  const up = must(shapesOf(tool, [a, b], 'label')[0])
  expect(up).toMatchObject({ side: 'above', color: WHITE, background: BLUE, keepInside: true })
  expect(up.at.x).toBe(150)
  expect(up.at.y).toBeLessThanOrEqual(350)

  const down = must(shapesOf(tool, [a, lower], 'label')[0])
  expect(down).toMatchObject({ side: 'below', color: WHITE, keepInside: true })
  expect(down.at.x).toBe(150)
  expect(down.at.y).toBeGreaterThanOrEqual(450)
})

test('the change of the price has a real minus sign and no plus', () => {
  expect(lines(priceRange, [a, b])).toEqual(['50.0 (50.00%)'])
  expect(lines(priceRange, [a, lower])).toEqual(['−50.0 (−50.00%)'])
  expect(lines(priceRange, [a, a])).toEqual(['0.0 (0.00%)'])
  // Too small to show, so it isn't "−0.0".
  expect(lines(priceRange, [a, { time: 200, price: 99.999 }])).toEqual(['0.0 (0.00%)'])
  // There is no percentage of zero.
  expect(lines(priceRange, [{ time: 0, price: 0 }, a])).toEqual(['100.0 (0.00%)'])
})

test('a date range tells the bars, the time and the volume', () => {
  const later = { time: 400, price: 150 }
  expect(lines(dateRange, [a, later])).toEqual(['30 bars, 5m', 'Vol 60'])
  expect(lines(dateRange, [later, a])).toEqual(['−30 bars, −5m', 'Vol 60'])
  expect(lines(dateRange, [a, a])).toEqual(['0 bars, 0m', 'Vol 0'])
})

test.each([
  [3 * DAY + 4 * HOUR + 5 * MINUTE, '3d 4h'],
  [2 * HOUR + 34 * MINUTE, '2h 34m'],
  [7 * MINUTE, '7m'],
  [2 * HOUR, '2h'],
  [DAY + 5 * MINUTE, '1d 5m'],
  [0, '0m'],
  [-(2 * HOUR + 34 * MINUTE), '−2h 34m'],
])('%i seconds are %s', (seconds, text) => {
  const view = testView({ barsBetween: () => 22 })
  expect(lines(dateRange, [{ time: 0, price: 1 }, { time: seconds, price: 2 }], view)[0]).toBe(`22 bars, ${text}`)
})

test.each([
  [0.12345, '0.123'],
  [12.5, '12.5'],
  [999.9999, '1K'],
  [16_220, '16.22K'],
  [999_999, '1M'],
  [3_456_000, '3.46M'],
])('a volume of %d is %s', (volume, text) => {
  const bar: Bar = { time: 0, open: 1, high: 1, low: 1, close: 1, volume }
  const view = testView({ bars: [bar, { ...bar, time: 10 }] })
  expect(lines(dateRange, [{ time: 0, price: 1 }, { time: 10, price: 1 }], view)[1]).toBe(`Vol ${text}`)
})

test.each([datePriceRange, measure])('$kind tells everything in three lines', (tool) => {
  expect(lines(tool, [a, b])).toEqual(['50.0 (50.00%)', '10 bars, 2m', 'Vol 20'])
})

test('only a falling measure is red', () => {
  const colors = (tool: Tool) => [
    shapesOf(tool, [a, lower], 'polygon')[0]?.fill,
    shapesOf(tool, [a, lower], 'label')[0]?.background,
    ...shapesOf(tool, [a, lower], 'line').map((l) => l.color),
  ]
  expect(colors(measure)).toEqual([fade(RED, 0.2), RED, RED, RED])
  expect(colors(datePriceRange)).toEqual([fade(BLUE, 0.2), BLUE, BLUE, BLUE])
})

test('both prices are marked on the axis, for a measure always', () => {
  for (const tool of [priceRange, dateRange, datePriceRange]) {
    const labels = tool.priceLabels?.([a, lower], IDLE)
    expect(labels).toMatchObject([{ price: 100, color: BLUE }, { price: 50, color: BLUE }])
    expect(labels?.some((l) => l.always)).toBe(false)
  }
  expect(measure.priceLabels?.([a, b], IDLE)).toEqual([
    { price: 100, color: BLUE, always: true },
    { price: 150, color: BLUE, always: true },
  ])
  expect(measure.priceLabels?.([a, lower], IDLE)).toMatchObject([{ color: RED }, { color: RED }])
  expect(measure.priceLabels?.([a], IDLE)).toHaveLength(1)
})

test.each(ALL)('$kind copes with one point, no size and no bars', (tool) => {
  expect(tool.shapes([a], testView(), { selected: false, drafting: true })).toEqual([])

  const empty = testView({ bars: [], barsBetween: () => NaN })
  for (const end of [a, { time: 200, price: 100 }, { time: 100, price: 150 }, b]) {
    for (const view of [testView(), empty]) {
      const shapes = tool.shapes([a, end], view, IDLE)
      expect(shapes.length).toBeGreaterThan(0)
      // JSON turns NaN and Infinity into null.
      expect(JSON.stringify(shapes)).not.toMatch(/NaN|Infinity|∞|null/)
    }
  }
})
