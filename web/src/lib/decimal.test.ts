import { expect, test } from 'vitest'
import { orderCost, parseUnits, toDecimal } from './decimal'

test.each([
  ['60000.5', 1, 600005n],
  ['0.001', 3, 1n],
  ['5', 2, 500n],
  ['1.50', 1, 15n],
  ['1.55', 1, null],
  ['', 1, null],
  ['.5', 1, null],
  ['-1', 1, null],
  ['1e3', 1, null],
  ['1,5', 1, null],
])('%s with %i decimals is %s units', (text, decimals, want) => {
  expect(parseUnits(text, decimals)).toBe(want)
})

test('the cost matches the calculation in the engine', () => {
  // The same numbers as in internal/engine/place_test.go.
  expect(orderCost(590000n, 100n, 10, '0.000500')).toEqual({ margin: 590_000_000n, fee: 2_950_000n })
  expect(orderCost(300001n, 1n, 10, '0.000500')).toEqual({ margin: 3_000_010n, fee: 15_001n })
})

test('units become text again', () => {
  expect(toDecimal(2_950_000n, 6)).toBe('2.950000')
  expect(toDecimal(-1n, 6)).toBe('-0.000001')
  expect(toDecimal(7n, 0)).toBe('7')
})
