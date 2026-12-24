import { expect, test } from 'vitest'
import type { Bar } from './types'
import { indexOfTime, timeOfIndex } from './view'

const bar = (time: number): Bar => ({ time, open: 1, high: 1, low: 1, close: 1, volume: 1 })
// Nobody traded at 120 and 180.
const bars = [bar(0), bar(60), bar(240), bar(300)]

test('a time and its place on the chart belong together, also between, before, and after the bars', () => {
  const places = [[0, 0], [60, 1], [150, 1.5], [240, 2], [300, 3], [-120, -2], [420, 5], [330, 3.5]] as const
  for (const [time, index] of places) {
    expect(indexOfTime(bars, time, 60), String(time)).toBeCloseTo(index)
    expect(timeOfIndex(bars, index, 60), String(index)).toBeCloseTo(time)
  }
})

test('a chart without bars still has places', () => {
  expect(indexOfTime([], 120, 60)).toBe(2)
  expect(timeOfIndex([], 2, 60)).toBe(120)
})
