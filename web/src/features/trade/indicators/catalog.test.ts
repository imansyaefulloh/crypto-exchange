import { expect, test } from 'vitest'
import type { PriceBar } from '../priceBars'
import { calculate, create, INDICATORS, MAX_INDICATORS, parseIndicators, problemOf, textOf, titleOf, writeIndicators, type Indicator, type IndicatorKind } from './catalog'

const HOUR = 3600
const bar = (i: number, high: number, low: number, close: number, more: Partial<PriceBar> = {}): PriceBar => ({ time: i * HOUR, open: close, high, low, close, volume: 1, ...more })
const closes = (...prices: number[]) => prices.map((p, i) => bar(i, p, p, p))
/** Calculates with these inputs, rounded so that they can be compared. */
const values = (kind: IndicatorKind, inputs: Indicator['inputs'], bars: PriceBar[]) => {
  const indicator = create(kind, [])
  return calculate({ ...indicator, inputs: { ...indicator.inputs, ...inputs } }, bars).map((line) => line.map((v) => (v === null ? null : Number(v.toFixed(4)))))
}

test('MA is the average of the last prices, and starts when there are enough', () => {
  expect(values('ma', { length: 3 }, closes(1, 2, 3, 4, 8))).toEqual([[null, null, 2, 3, 5]])
  expect(values('ma', { length: 9 }, closes(1, 2, 3))).toEqual([[null, null, null]])
  expect(values('ma', { length: 1 }, [])).toEqual([[]])
})

test('EMA starts with an average, and then new prices count more', () => {
  expect(values('ema', { length: 3 }, closes(2, 4, 6, 10, 2))).toEqual([[null, null, 4, 7, 4.5]])
})

test('the price that an indicator uses can be chosen', () => {
  const bars = [bar(0, 12, 6, 9, { open: 7 })]
  const of = (source: string) => values('ma', { length: 1, source }, bars)[0]?.[0]
  expect(['open', 'high', 'low', 'close', 'hl2', 'hlc3', 'ohlc4'].map(of)).toEqual([7, 12, 6, 9, 9, 9, 8.5])
})

test('Bollinger Bands are some standard deviations around the average', () => {
  expect(values('bollinger', { length: 3, factor: 2 }, closes(1, 2, 3))).toEqual([[null, null, 2], [null, null, 3.633], [null, null, 0.367]])
  expect(values('bollinger', { length: 3, factor: 1 }, closes(1, 2, 3))[1]).toEqual([null, null, 2.8165])
})

test('RSI is the same as in a well-known example', () => {
  // By StockCharts. Its prices have more digits than we see, so it's about 0.1 off.
  const prices = [44.34, 44.09, 44.15, 43.61, 44.33, 44.83, 45.1, 45.42, 45.84, 46.08, 45.89, 46.03, 45.61, 46.28, 46.28, 46.0, 46.03, 46.41, 46.22, 45.64]
  const [rsi] = values('rsi', { length: 14 }, closes(...prices))
  expect(rsi?.slice(0, 14)).toEqual(Array(14).fill(null))
  ;[70.53, 66.32, 66.55, 69.41, 66.36, 57.97].forEach((want, i) => { expect(Math.abs((rsi?.[14 + i] ?? 0) - want)).toBeLessThan(0.1) })
})

test('RSI has a value when the price only rises, only falls, or stands still', () => {
  expect(values('rsi', { length: 2 }, closes(1, 2, 3))[0]?.[2]).toBe(100)
  expect(values('rsi', { length: 2 }, closes(3, 2, 1))[0]?.[2]).toBe(0)
  expect(values('rsi', { length: 2 }, closes(2, 2, 2))[0]?.[2]).toBe(50)
})

test('MACD compares two EMAs, and its signal is the EMA of that', () => {
  expect(values('macd', { fast: 2, slow: 3, signal: 2 }, closes(2, 4, 6, 10, 2))).toEqual([
    [null, null, null, 0.1667, -0.5185],
    [null, null, 1, 1.3333, -0.3889],
    [null, null, null, 1.1667, 0.1296],
  ])
})

test('ATR also counts the gap to the candle before', () => {
  const bars = [bar(0, 10, 8, 9), bar(1, 12, 9, 11), bar(2, 11, 5, 6), bar(3, 20, 19, 20)]
  expect(values('atr', { length: 1 }, bars)).toEqual([[2, 3, 6, 14]])
  expect(values('atr', { length: 2 }, bars)).toEqual([[null, 2.5, 4.25, 9.125]])
  expect(values('atr', { length: 2, smoothing: 'sma' }, bars)).toEqual([[null, 2.5, 4.5, 10]])
  expect(values('atr', { length: 2, smoothing: 'ema' }, bars)).toEqual([[null, 2.5, 4.8333, 10.9444]])
})

test('SuperTrend stays on one side until the price closes beyond it', () => {
  const bars = [bar(0, 10, 8, 9), bar(1, 12, 11, 12), bar(2, 13, 12, 12.5), bar(3, 12, 10, 11)]
  expect(values('supertrend', { length: 1, factor: 1 }, bars)).toEqual([[null, 8.5, 11.5, null], [11, null, null, 13.5]])
})

test('CVD adds up what was bought minus what was sold', () => {
  const at = (hour: number, volume: number, bought?: number) => bar(hour, 1, 1, 1, { volume, bought })
  // Without knowing the buys, half of them are neutral.
  const bars = [at(22, 10, 7), at(23, 10, 2), at(24, 5), at(25, 3, 3)]
  expect(values('cvd', { reset: 'never' }, bars)).toEqual([[4, -2, -2, 1]])
  expect(values('cvd', { reset: 'day' }, bars)).toEqual([[4, -2, 0, 3]])
  // 1970 began on a Thursday, so Monday is the fifth day.
  const week = [at(4 * 24 - 1, 2, 2), at(4 * 24, 1, 1), at(5 * 24, 1, 1)]
  expect(values('cvd', { reset: 'week' }, week)).toEqual([[2, 1, 2]])
})

test('every indicator has one value for each bar and line', () => {
  for (const kind of Object.keys(INDICATORS) as IndicatorKind[]) {
    const result = calculate(create(kind, []), closes(...Array.from({ length: 200 }, (_, i) => 100 + Math.sin(i))))
    expect(result).toHaveLength(INDICATORS[kind].lines.length)
    for (const line of result) expect(line).toHaveLength(200)
    expect(result.flat().every((v) => v === null || Number.isFinite(v))).toBe(true)
    expect(result.some((line) => line.at(-1) !== null)).toBe(true)
  }
})

test('several averages get different lengths and colors', () => {
  const three = [0, 1, 2].reduce<Indicator[]>((all) => [...all, create('ma', all)], [])
  expect(three.map(titleOf)).toEqual(['MA 7 close', 'MA 25 close', 'MA 99 close'])
  expect(new Set(three.map((i) => i.colors[0])).size).toBe(3)
  expect(new Set(three.map((i) => i.id)).size).toBe(3)
  expect(titleOf(create('macd', []))).toBe('MACD 12 26 9 close')
  // Some choices are only worth a word when they are unusual.
  const [atr, cvd] = [create('atr', []), create('cvd', [])]
  expect([atr, cvd].map(titleOf)).toEqual(['ATR 14', 'CVD'])
  expect(titleOf({ ...atr, inputs: { length: 9, smoothing: 'ema' } })).toBe('ATR 9 ema')
  expect(titleOf({ ...cvd, inputs: { reset: 'day' } })).toBe('CVD day')
})

test('impossible values are explained', () => {
  const rsi = INDICATORS.rsi
  expect(problemOf(rsi, { length: 14, source: 'close', upper: 70, lower: 30 })).toBe('')
  expect(problemOf(rsi, { length: 0, source: 'close', upper: 70, lower: 30 })).toBe('Length must be a whole number from 1 to 500.')
  expect(problemOf(rsi, { length: 2.5, source: 'close', upper: 70, lower: 30 })).toBe('Length must be a whole number from 1 to 500.')
  expect(problemOf(rsi, { length: 14, source: 'close', upper: 30, lower: 30 })).toBe('The upper line must be above the lower one.')
  expect(problemOf(INDICATORS.macd, { fast: 26, slow: 12, signal: 9, source: 'close' })).toBe('The fast length must be shorter than the slow one.')
  expect(problemOf(INDICATORS.bollinger, { length: 20, source: 'close', factor: 0 })).toBe('Standard deviations must be a number from 0.1 to 50.')
  expect(problemOf(INDICATORS.bollinger, { length: 20, source: 'close', factor: 2.5 })).toBe('')
})

test('saved indicators come back, and broken ones are ignored', () => {
  const mine = [create('ma', []), { ...create('rsi', []), hidden: true }]
  expect(parseIndicators(writeIndicators(mine))).toEqual(mine)
  for (const text of [null, '', 'x', '{}', 'null', '[null]', '[{"id":"a","kind":"toString","inputs":{},"colors":[]}]', '[{"kind":"ma"}]']) expect(parseIndicators(text)).toEqual([])

  const [ma] = mine
  if (!ma) throw new Error('no MA')
  // Values that we don't allow, for example from an older version, become the usual ones.
  const [fixed] = parseIndicators(JSON.stringify([{ ...ma, inputs: { length: 1e9, source: 'moon', old: 1 }, colors: ['url(x)'] }]))
  expect(fixed).toEqual({ ...ma, inputs: { length: 7, source: 'close' }, colors: [INDICATORS.ma.lines[0]?.color] })
  expect(parseIndicators(JSON.stringify([ma, ma]))).toHaveLength(1)
  expect(parseIndicators(JSON.stringify(Array.from({ length: 50 }, (_, i) => ({ ...ma, id: String(i) }))))).toHaveLength(MAX_INDICATORS)
})

test('a value has the digits of its scale, and there is no minus before zero', () => {
  const decimals = { price: 1, quantity: 3 }
  expect(textOf(create('ma', []), 46123.456, decimals)).toBe('46,123.5')
  expect(textOf(create('macd', []), -1234.5, decimals)).toBe('-1,234.50')
  expect(textOf(create('cvd', []), 0.3 - 0.2 - 0.1 - 1e-16, decimals)).toBe('0.000')
})
