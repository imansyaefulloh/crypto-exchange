import { expect, test } from 'vitest'
import type { Candle } from './candles'
import { baseOf, endOf, isInterval, joinCandles, startOf } from './intervals'

test('only sensible lengths are intervals', () => {
  for (const good of ['1m', '7m', '59m', '23h', '365d', '52w', '1M', '12M']) expect(isInterval(good), good).toBe(true)
  for (const bad of ['', 'm', '0m', '07m', '60m', '24h', '366d', '53w', '13M', '7y', '-7m', '7.5m', '7m ']) expect(isInterval(bad), bad).toBe(false)
})

// The same values as in custom_test.go. Both must agree, or live candles would be in the wrong place.
test('candles start at the same time as on the server', () => {
  const starts = {
    '7m': '2026-12-23T23:34:00Z', '59m': '2026-12-23T23:36:00Z', '45m': '2026-12-23T23:15:00Z', '5h': '2026-12-23T20:00:00Z', '23h': '2026-12-23T23:00:00Z',
    '1w': '2026-12-21T00:00:00Z', '7d': '2026-12-21T00:00:00Z',
    '1M': '2026-12-01T00:00:00Z', '3M': '2026-10-01T00:00:00Z', '5M': '2026-09-01T00:00:00Z', '12M': '2026-01-01T00:00:00Z',
  }
  for (const [interval, start] of Object.entries(starts)) expect(startOf(interval, '2026-12-23T23:39:59Z'), interval).toBe(start)
})

test('candles are joined from the longest ones that fit', () => {
  const bases = { '5m': '5m', '7m': '1m', '9m': '3m', '45m': '15m', '10h': '2h', '18h': '6h', '3d': '1d', '2w': '1w', '1M': '1d' }
  for (const [interval, base] of Object.entries(bases)) expect(baseOf(interval), interval).toBe(base)
})

test('joining keeps the first open, the extremes, the last close, and all volume', () => {
  const candle = (time: string, open: string, high: string, low: string, close: string, volume: string): Candle => ({ time: `2026-01-02T${time}:00Z`, open, high, low, close, volume })
  expect(
    joinCandles([candle('00:00', '5', '8', '4', '6', '0.1'), candle('00:03', '6', '10', '2', '3', '0.2'), candle('00:07', '3', '3', '3', '3', '1.0')], '7m'),
  ).toEqual([candle('00:00', '5', '10', '2', '3', '0.3'), candle('00:07', '3', '3', '3', '3', '1.0')])
  expect(joinCandles([], '7m')).toEqual([])
})

test('joining adds up what was bought, unless a part is unknown', () => {
  const candle = (minute: number, buy_volume?: string): Candle => ({ time: `2026-01-02T12:0${String(minute)}:00Z`, open: '1', high: '1', low: '1', close: '1', volume: '1.000', buy_volume })
  expect(joinCandles([candle(1, '0.300'), candle(2, '0.400')], '7m')[0]?.buy_volume).toBe('0.700')
  expect(joinCandles([candle(1, '0.300'), candle(2)], '7m')[0]?.buy_volume).toBeUndefined()
})

test('a candle ends when the next one starts', () => {
  const end = (interval: string, time: string) => new Date(endOf(interval, Date.parse(time))).toISOString()
  expect(end('1m', '2026-01-02T12:00:48Z')).toBe('2026-01-02T12:01:00.000Z')
  expect(end('1m', '2026-01-02T12:01:00Z')).toBe('2026-01-02T12:02:00.000Z')
  expect(end('1w', '2026-01-02T12:00:00Z')).toBe('2026-01-05T00:00:00.000Z')
  // The last one of a day can be shorter.
  expect(end('7h', '2026-01-02T22:00:00Z')).toBe('2026-01-03T00:00:00.000Z')
  expect(end('1M', '2026-02-10T00:00:00Z')).toBe('2026-03-01T00:00:00.000Z')
  expect(end('3M', '2026-11-10T00:00:00Z')).toBe('2027-01-01T00:00:00.000Z')
})
