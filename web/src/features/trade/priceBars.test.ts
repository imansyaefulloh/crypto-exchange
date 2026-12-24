import { expect, test } from 'vitest'
import { CHART_TYPES, type ChartType } from './chartTypes'
import type { Bar } from './drawings/types'
import { brickSize, priceBars } from './priceBars'

// Every candle has a range of 10, so a brick is 10 high too.
const candles = (...closes: number[]): Bar[] => closes.map((close, i) => ({ time: i * 60, open: close, high: close + 5, low: close - 5, close, volume: 1 }))
/** Small moves at the end, so that the size of a brick stays 10. */
const calm = (last: number) => Array.from({ length: 16 }, () => last)
const draw = (type: ChartType, ...closes: number[]) => priceBars(type, candles(...closes, ...calm(closes.at(-1) ?? 0)), 60, 1)
const moves = (type: ChartType, ...closes: number[]) => draw(type, ...closes).map((b) => [b.open, b.close])

test('most types draw the candles as they are', () => {
  const all = candles(100, 110)
  for (const type of ['bars', 'candles', 'hollow', 'line', 'area', 'baseline'] as const) expect(priceBars(type, all, 60, 1)).toBe(all)
})

test('Heikin Ashi averages each candle with the one before', () => {
  const bar = { time: 0, open: 10, high: 20, low: 6, close: 12, volume: 1 }
  expect(priceBars('heikinAshi', [bar, { ...bar, time: 60, open: 12, high: 13, low: 12, close: 13 }], 60, 1)).toEqual([
    { time: 0, open: 11, high: 20, low: 6, close: 12, volume: 1 },
    { time: 60, open: 11.5, high: 13, low: 11.5, close: 12.5, volume: 1 },
  ])
})

test('a brick is as high as an average candle, but never too small', () => {
  expect(brickSize(candles(...calm(100)), 1)).toBe(10)
  expect(brickSize(candles(100), 0.1)).toBe(10)
  expect(brickSize([{ time: 0, open: 1, high: 1, low: 1, close: 1, volume: 0 }], 0.1)).toBe(0.1)
  // Long ago, the price moved by 100,000.
  expect(brickSize(candles(200_000, 100_000, ...calm(100_000)), 1)).toBe(100)
})

test('Renko needs one brick to go on, and two to turn around', () => {
  expect(moves('renko', 100, 109, 125)).toEqual([[100, 110], [110, 120]])
  expect(moves('renko', 100, 120, 101)).toEqual([[100, 110], [110, 120]])
  expect(moves('renko', 100, 120, 100)).toEqual([[100, 110], [110, 120], [110, 100]])
  expect(moves('renko', 100, 80)).toEqual([[100, 90], [90, 80]])
})

test('Line Break turns around only below the last three lines', () => {
  expect(moves('lineBreak', 100, 110, 105, 120, 130, 101)).toEqual([[100, 110], [110, 120], [120, 130]])
  expect(moves('lineBreak', 100, 110, 120, 130, 140, 109)).toEqual([[100, 110], [110, 120], [120, 130], [130, 140], [130, 109]])
})

test('Kagi gets thick above the last high and thin below the last low', () => {
  const lines = draw('kagi', 100, 130, 125, 140, 120, 160, 90, 110)
  expect(lines.map((b) => [b.open, b.close, b.thick, b.turn])).toEqual([
    [100, 140, true, undefined],
    [140, 120, true, undefined],
    [120, 160, true, undefined],
    [160, 90, true, 120],
    [90, 110, false, undefined], // It stays thin until the next high.
  ])
  expect(draw('kagi', 100, 80, 95, 85, 110).map((b) => [b.open, b.close, b.thick, b.turn])).toEqual([
    [100, 80, false, undefined],
    [80, 95, false, undefined],
    [95, 85, false, undefined],
    [85, 110, false, 95],
  ])
})

test('Point & Figure needs three boxes to turn around', () => {
  expect(moves('pointFigure', 100, 129, 100)).toEqual([[100, 120]]) // only two
  expect(moves('pointFigure', 100, 129, 90, 80, 111)).toEqual([[100, 120], [110, 80], [90, 110]])
  expect(moves('pointFigure', 100, 80)).toEqual([[100, 80]])
  expect(draw('pointFigure', 100, 120)[0]?.box).toBe(10)
})

test('every type gives the chart rising times, and loses no volume', () => {
  const wild = candles(...Array.from({ length: 300 }, (_, i) => 1000 + 400 * Math.sin(i / 7) + 90 * Math.sin(i * 3)), ...calm(500))
  for (const type of Object.keys(CHART_TYPES) as ChartType[]) {
    const bars = priceBars(type, wild, 60, 0.1)
    expect(bars.length, type).toBeGreaterThan(3)
    expect(bars.every((b, i) => i === 0 || b.time > (bars[i - 1]?.time ?? 0)), type).toBe(true)
    expect(bars.every((b) => b.high >= Math.max(b.open, b.close) && b.low <= Math.min(b.open, b.close)), type).toBe(true)
    expect(bars.reduce((sum, b) => sum + b.volume, 0), type).toBeCloseTo(wild.length)
  }
})

test('no candles, and a price that never moves', () => {
  for (const type of Object.keys(CHART_TYPES) as ChartType[]) {
    expect(priceBars(type, [], 60, 1)).toEqual([])
    expect(priceBars(type, candles(100, 100), 60, 1).at(-1)?.close, type).toBe(100)
  }
})

test('every type keeps what was bought', () => {
  const some = candles(100, 125, 135, 90, 95).map((c) => ({ ...c, volume: 4, bought: 3 }))
  for (const type of Object.keys(CHART_TYPES) as ChartType[]) {
    const bars = priceBars(type, some, 60, 1)
    expect(bars.reduce((sum, b) => sum + (b.bought ?? 0), 0) / bars.reduce((sum, b) => sum + b.volume, 0), type).toBeCloseTo(0.75)
  }
  // One candle without a move has a bar too. If the buys are unknown, half of the volume is neutral.
  expect(priceBars('renko', some.slice(0, 1), 60, 1)[0]?.bought).toBe(3)
  expect(priceBars('renko', candles(100), 60, 1)[0]?.bought).toBe(0.5)
})
