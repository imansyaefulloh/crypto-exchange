import { expect, test } from 'vitest'
import { isHit } from './hit'
import type { Shape } from './types'

const at = (x: number, y: number) => ({ x, y })
const square = [at(0, 0), at(100, 0), at(100, 100), at(0, 100)]

test.each<[string, Shape, [number, number, boolean][]]>([
  ['a line', { type: 'line', from: at(0, 0), to: at(100, 100), color: '' }, [[50, 50, true], [50, 56, true], [50, 70, false], [110, 110, false]]],
  ['a line without length', { type: 'line', from: at(5, 5), to: at(5, 5), color: '' }, [[5, 9, true], [5, 20, false]]],
  ['a wide path', { type: 'path', points: [at(0, 0), at(100, 0)], color: '', width: 20 }, [[50, 10, true], [50, 12, false]]],
  ['a filled area', { type: 'polygon', points: square, fill: 'red' }, [[50, 50, true], [103, 50, true], [120, 50, false]]],
  ['an empty area', { type: 'polygon', points: square, stroke: 'red' }, [[50, 50, false], [98, 50, true], [50, 2, true], [2, 50, true]]],
  ['a decoration', { type: 'line', from: at(0, 0), to: at(100, 0), color: '', hit: false }, [[50, 0, false]]],
  ['a label', { type: 'label', at: at(0, 0), lines: ['x'], color: '' }, [[0, 0, false]]],
])('a click finds %s', (_, shape, places) => {
  for (const [x, y, hit] of places) expect(isHit([shape], at(x, y)), `${String(x)}, ${String(y)}`).toBe(hit)
})
