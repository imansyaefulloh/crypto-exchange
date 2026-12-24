import { expect, test } from 'vitest'
import { parseDrawings, writeDrawings } from './saved'
import type { Drawing } from './types'

const line: Drawing = { id: 'a', kind: 'trendline', points: [{ time: 1, price: 2.5 }, { time: 3, price: 4 }], locked: true }

test('drawings survive being saved', () => {
  expect(parseDrawings(writeDrawings([line]))).toEqual([line])
  expect(writeDrawings([{ ...line, points: [{ time: 1.7, price: 0.1 + 0.2 }] }])).toContain('{"time":2,"price":0.3}')
})

test('what we do not understand is left out', () => {
  for (const text of [null, '', 'x', '{}', 'null', '3']) expect(parseDrawings(text)).toEqual([])
  const broken = [null, 1, {}, { ...line, kind: 'spiral' }, { ...line, kind: 'toString' }, { ...line, points: [] }, { ...line, points: [{ time: null, price: 1 }] }, { ...line, id: 1 }]
  expect(parseDrawings(JSON.stringify([...broken, line]))).toEqual([line])
})
