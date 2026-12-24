import { expect, test } from 'vitest'
import type { Candle } from '../trade/candles'
import { duration, liquidationPrice, replay } from './replay'

const candle = (minutes: number, low: string, high: string): Candle => ({
  time: new Date(Date.UTC(2026, 0, 2, 0, minutes)).toISOString(), open: '100.0', high, low, close: '100.0', volume: '1',
})
const day = [candle(0, '99.0', '101.0'), candle(15, '95.0', '102.0'), candle(30, '99.0', '108.0')]
const trade = { candles: day, last: '104.0', maintenanceRate: '0.005000' }

test('the liquidation price is where the rest of the margin is the maintenance margin', () => {
  // The same formula as position.liquidationPrice in the engine.
  expect(liquidationPrice(100, 'buy', 10, 0.005)).toBeCloseTo(90 / 0.995)
  expect(liquidationPrice(100, 'sell', 10, 0.005)).toBeCloseTo(110 / 1.005)
})

test('without leverage, a long position cannot be liquidated', () => {
  expect(liquidationPrice(100, 'buy', 1, 0.005)).toBe(0)
})

test('a position that survives wins or loses the move times its leverage', () => {
  expect(replay({ ...trade, side: 'buy', leverage: 10 })).toMatchObject({ entry: 100, end: null, change: 0.4 })
  expect(replay({ ...trade, side: 'sell', leverage: 5 })).toMatchObject({ end: null, change: -0.2 })
})

test('the first candle that touches the liquidation price ends the position', () => {
  // Long 25x ends at 96.5, which the second candle reaches. Short 20x ends at 104.5, in the third.
  expect(replay({ ...trade, side: 'buy', leverage: 25 })).toMatchObject({ end: 1, minutes: 30 })
  expect(replay({ ...trade, side: 'sell', leverage: 20 })).toMatchObject({ end: 2, minutes: 45 })
})

test('there is nothing to replay without trades', () => {
  expect(replay({ ...trade, candles: [], side: 'buy', leverage: 10 })).toBeNull()
  expect(replay({ ...trade, last: null, side: 'buy', leverage: 10 })).toBeNull()
})

test.each([[15, '15 minutes'], [60, '1 hour'], [75, '1 hour 15 minutes'], [150, '2 hours 30 minutes']])('%i minutes read as "%s"', (minutes, text) => {
  expect(duration(minutes)).toBe(text)
})
