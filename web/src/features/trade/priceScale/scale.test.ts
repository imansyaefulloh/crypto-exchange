import { expect, test } from 'vitest'
import { parseScale, remaining } from './scale'

test('everything is off at first, and nonsense is ignored', () => {
  const off = { locked: false, priceOnly: false, inverted: false, countdown: false }
  expect(parseScale(null)).toEqual(off)
  expect(parseScale('null')).toEqual(off)
  expect(parseScale('nonsense')).toEqual(off)
  expect(parseScale('{"inverted":true,"locked":1}')).toEqual({ ...off, inverted: true })
})

test('the time that is left is short, but never ambiguous', () => {
  expect(remaining(59_400)).toBe('01:00') // It says 00:00 only at the end.
  expect(remaining(5_000)).toBe('00:05')
  expect(remaining(0)).toBe('00:00')
  expect(remaining(3_599_000)).toBe('59:59')
  expect(remaining(3_600_000)).toBe('01:00:00')
  expect(remaining(86_400_000 + 3_600_000 * 5)).toBe('1d 05h')
})
