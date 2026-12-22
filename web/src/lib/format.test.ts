import { expect, test } from 'vitest'
import { formatDecimal } from './format'

test.each([
  ['100.500000', 2, '100.50'],
  ['1234567.000000', 2, '1,234,567.00'],
  ['0.000001', 2, '0.000001'],
  ['-1234.5', 2, '-1,234.50'],
  ['60000.1', 1, '60,000.1'],
  ['5', 0, '5'],
  // Too large for a JavaScript number, but still exact.
  ['9223372036854.775807', 2, '9,223,372,036,854.775807'],
])('%s with at least %i decimals is %s', (value, decimals, want) => {
  expect(formatDecimal(value, decimals)).toBe(want)
})
