import { describe, expect, test } from 'vitest'
import { fade, GRAY, GREEN, RED, WHITE } from './colors'
import { longPosition, shortPosition } from './position'
import { IDLE, shapesOf, testView } from './testView'
import type { Bar, Point, State, Tool } from './types'

const SELECTED: State = { selected: true, drafting: false }
const DRAFTING: State = { selected: false, drafting: true }

const bar = (time: number, high: number, low: number, close: number): Bar => ({ time, open: 100, high, low, close, volume: 1 })
const saved = (entry: number, target: number, stop: number, left = 100, right = 200): Point[] => [
  { time: left, price: entry },
  { time: right, price: target },
  { time: right, price: stop },
]
const area = (x1: number, y1: number, x2: number, y2: number) => [{ x: x1, y: y1 }, { x: x2, y: y1 }, { x: x2, y: y2 }, { x: x1, y: y2 }]
const labels = (tool: Tool, points: Point[], view = testView(), state = SELECTED) => shapesOf(tool, points, 'label', view, state)
const complete = (tool: Tool, point: Point, view = testView()) => tool.complete?.([point], view)
const drag = (tool: Tool, points: Point[], index: number, to: Point, view = testView()) => tool.drag?.(points, index, to, view)

describe('placing', () => {
  test('one click makes a whole forecast that fits the zoom', () => {
    expect(longPosition.clicks).toBe(1)
    expect(shortPosition.clicks).toBe(1)
    expect(complete(longPosition, { time: 100, price: 200 })).toEqual(saved(200, 285, 115, 100, 190))
    expect(complete(shortPosition, { time: 100, price: 200 })).toEqual(saved(200, 115, 285, 100, 190))
  })

  test('it is at least 5 bars wide', () => {
    expect(complete(longPosition, { time: 100, price: 200 }, testView({ width: 100 }))?.[1]?.time).toBe(150)
    // Without bars, one counts as a minute.
    expect(complete(longPosition, { time: 100, price: 200 }, testView({ bars: [] }))?.[1]?.time).toBe(400)
  })

  test('prices are rounded to the tick and stay above 0', () => {
    expect(complete(longPosition, { time: 100, price: 200.04 }, testView({ height: 501 }))?.map((p) => p.price)).toEqual([200, 285.2, 114.8])
    expect(complete(longPosition, { time: 100, price: 20 })?.[2]?.price).toBe(0.1)
    expect(complete(shortPosition, { time: 100, price: 20 })?.[1]?.price).toBe(0.1)
    expect(complete(longPosition, { time: 100, price: -5 })?.map((p) => p.price)).toEqual([0.2, 85.2, 0.1])
  })
})

describe('drawing', () => {
  test('a green area to the target, a red one to the stop and a line at the entry', () => {
    const view = testView({ bars: [] })
    expect(longPosition.shapes(saved(100, 150, 80), view, IDLE)).toEqual([
      { type: 'polygon', points: area(100, 400, 200, 350), fill: fade(GREEN, 0.25) },
      { type: 'polygon', points: area(100, 400, 200, 420), fill: fade(RED, 0.25) },
      { type: 'line', from: { x: 100, y: 400 }, to: { x: 200, y: 400 }, color: GRAY, width: 1 },
    ])
  })

  const progress = (tool: Tool, points: Point[], bars: Bar[]) => {
    const view = testView({ bars })
    return { area: shapesOf(tool, points, 'polygon', view)[2], line: shapesOf(tool, points, 'line', view)[1] }
  }

  test('shows where the target was reached, and ignores later bars', () => {
    expect(progress(longPosition, saved(100, 150, 80), [bar(110, 120, 90, 110), bar(120, 155, 100, 140), bar(130, 140, 70, 75)])).toEqual({
      area: { type: 'polygon', points: area(100, 400, 120, 350), fill: fade(GREEN, 0.25) },
      line: { type: 'line', from: { x: 100, y: 400 }, to: { x: 120, y: 350 }, color: GRAY, width: 1, dashed: true },
    })
    expect(progress(shortPosition, saved(100, 80, 150), [bar(110, 120, 80, 110)]).area).toEqual(
      { type: 'polygon', points: area(100, 400, 110, 420), fill: fade(GREEN, 0.25) },
    )
  })

  test('a bar that reached both counts as the stop', () => {
    const reached = [bar(110, 160, 70, 110)]
    expect(progress(longPosition, saved(100, 150, 80), reached).line?.to).toEqual({ x: 110, y: 420 })
    expect(progress(shortPosition, saved(100, 80, 150), reached).line?.to).toEqual({ x: 110, y: 350 })
    expect(progress(longPosition, saved(100, 150, 80), reached).area?.fill).toBe(fade(RED, 0.25))
  })

  test('uses the last close within the span when neither was reached', () => {
    const bars = [bar(90, 999, 1, 100), bar(100, 999, 1, 100), bar(110, 120, 90, 110), bar(200, 120, 90, 95), bar(210, 999, 1, 100)]
    const result = progress(longPosition, saved(100, 150, 80), bars)
    expect(result.line?.to).toEqual({ x: 200, y: 405 })
    expect(result.area?.fill).toBe(fade(RED, 0.25))
  })

  test('shows no progress in the future', () => {
    expect(progress(longPosition, saved(100, 150, 80, 1000, 1100), testView().bars)).toEqual({ area: undefined, line: undefined })
  })

  test('before the click, it looks the same as after it', () => {
    const point = { time: 100, price: 200 }
    expect(longPosition.shapes([point], testView(), DRAFTING)).toEqual(
      longPosition.shapes(complete(longPosition, point) ?? [], testView(), DRAFTING),
    )
    expect(labels(longPosition, [point], testView(), DRAFTING)).toHaveLength(3)
  })
})

describe('labels', () => {
  test('only when selected or drafting', () => {
    expect(labels(longPosition, saved(100, 150, 80), testView(), IDLE)).toEqual([])
  })

  test('a long that reached its target', () => {
    const view = testView({ bars: [bar(110, 160, 90, 155)] })
    expect(labels(longPosition, saved(100, 150, 73), view)).toEqual([
      { type: 'label', at: { x: 150, y: 350 }, lines: ['Target: 50.0 (50.000%)'], color: WHITE, background: GREEN, side: 'above', keepInside: true },
      { type: 'label', at: { x: 150, y: 427 }, lines: ['Stop: 27.0 (27.000%)'], color: WHITE, background: RED, side: 'below', keepInside: true },
      { type: 'label', at: { x: 150, y: 400 }, lines: ['Closed PnL: +50.0', 'Risk/reward ratio: 1.85'], color: WHITE, background: GREEN, side: 'middle', keepInside: true },
    ])
  })

  test('a short that is open with a loss', () => {
    const view = testView({ bars: [bar(110, 210, 190, 206.5)] })
    expect(labels(shortPosition, saved(200, 150, 250), view)).toEqual([
      { type: 'label', at: { x: 150, y: 350 }, lines: ['Target: 50.0 (25.000%)'], color: WHITE, background: GREEN, side: 'below', keepInside: true },
      { type: 'label', at: { x: 150, y: 250 }, lines: ['Stop: 50.0 (25.000%)'], color: WHITE, background: RED, side: 'above', keepInside: true },
      { type: 'label', at: { x: 150, y: 300 }, lines: ['Open PnL: -6.5', 'Risk/reward ratio: 1'], color: WHITE, background: RED, side: 'middle', keepInside: true },
    ])
  })

  test('without bars, there is no result', () => {
    expect(labels(longPosition, saved(100, 150, 50), testView({ bars: [] }))[2]).toMatchObject({ lines: ['Risk/reward ratio: 1'], background: GREEN })
  })

  test('the entry makes room when an area is low', () => {
    expect(labels(longPosition, saved(100, 150, 95))[2]).toMatchObject({ at: { x: 150, y: 435 }, side: 'below' })
    // Close to the bottom of the pane, it goes to the top.
    expect(labels(longPosition, saved(20, 70, 15))[2]).toMatchObject({ at: { x: 150, y: 400 }, side: 'above' })
  })
})

describe('handles', () => {
  const long = saved(100, 150, 80)
  const short = saved(100, 80, 150)

  test('three at the left and one at the right', () => {
    expect(longPosition.handles?.(long, testView())).toEqual([{ x: 100, y: 350 }, { x: 100, y: 420 }, { x: 100, y: 400 }, { x: 200, y: 400 }])
  })

  test('target and stop only change their price and never cross the entry', () => {
    expect(drag(longPosition, long, 0, { time: 5, price: 170.04 })).toEqual(saved(100, 170, 80))
    expect(drag(longPosition, long, 0, { time: 5, price: 50 })).toEqual(saved(100, 100.1, 80))
    expect(drag(longPosition, long, 1, { time: 5, price: 130 })).toEqual(saved(100, 150, 99.9))
    expect(drag(longPosition, long, 1, { time: 5, price: -10 })).toEqual(saved(100, 150, 0.1))
    expect(drag(shortPosition, short, 0, { time: 5, price: 130 })).toEqual(saved(100, 99.9, 150))
    expect(drag(shortPosition, short, 1, { time: 5, price: 50 })).toEqual(saved(100, 80, 100.1))
  })

  test('the entry moves between target and stop, and stays a bar before the right', () => {
    expect(drag(longPosition, long, 2, { time: 50, price: 120 })).toEqual(saved(120, 150, 80, 50))
    expect(drag(longPosition, long, 2, { time: 300, price: 999 })).toEqual(saved(149.9, 150, 80, 190))
    expect(drag(shortPosition, short, 2, { time: 50, price: 10 })).toEqual(saved(80.1, 80, 150, 50))
  })

  test('the right handle only changes the right time', () => {
    expect(drag(longPosition, long, 3, { time: 300, price: 5 })).toEqual(saved(100, 150, 80, 100, 300))
    expect(drag(longPosition, long, 3, { time: 20, price: 5 })).toEqual(saved(100, 150, 80, 100, 110))
    expect(drag(longPosition, long, 3, { time: 20, price: 5 }, testView({ bars: [] }))).toEqual(saved(100, 150, 80, 100, 160))
  })
})

test('the price axis always shows the three prices', () => {
  expect(shortPosition.priceLabels?.(saved(100, 80, 150), IDLE)).toEqual([
    { price: 80, color: GREEN, always: true },
    { price: 100, color: '#787b86', always: true },
    { price: 150, color: RED, always: true },
  ])
  expect(longPosition.priceLabels?.([{ time: 1, price: 100 }], DRAFTING)).toEqual([{ price: 100, color: '#787b86', always: true }])
})
