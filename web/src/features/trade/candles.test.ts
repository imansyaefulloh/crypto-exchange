import { expect, test } from 'vitest'
import { mergeCandles, type Candle } from './candles'

const candle = (minute: number, volume: string, close = '1'): Candle => ({
  time: new Date(Date.UTC(2026, 0, 2, 12, minute)).toISOString().replace('.000', ''),
  open: '1', high: '1', low: '1', close, volume,
})

test('live candles continue the history without gaps or duplicates', () => {
  const history = [candle(0, '1'), candle(1, '2')]
  expect(mergeCandles(history, [candle(1, '3', '7'), candle(2, '1')])).toEqual([candle(0, '1'), candle(1, '3', '7'), candle(2, '1')])
})

test('an older live version does not replace a newer saved one', () => {
  expect(mergeCandles([candle(0, '10')], [candle(0, '9')])).toEqual([candle(0, '10')])
})

test('candles that did not change stay the same objects', () => {
  const history = [candle(0, '1'), candle(1, '2')]
  const merged = mergeCandles(history, [candle(2, '1')])
  expect(merged[0]).toBe(history[0])
  expect(merged[1]).toBe(history[1])
})

test('without history there is nothing to join', () => {
  expect(mergeCandles([], [candle(2, '1'), candle(1, '1')]).map((c) => c.time)).toEqual([candle(1, '1').time, candle(2, '1').time])
})
