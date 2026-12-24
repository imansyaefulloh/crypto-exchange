import type { IChartApi } from 'lightweight-charts'
import { beforeEach, expect, test, vi } from 'vitest'
import { fakeCanvas } from '../../../test/canvas'
import type { PriceBar } from '../priceBars'
import { create, INDICATORS, type IndicatorKind } from './catalog'
import { IndicatorLayer } from './layer'

vi.mock('lightweight-charts', () => ({ LineSeries: 'line', HistogramSeries: 'columns', LineStyle: { Dashed: 2 } }))

interface Row { time: number; value?: number; color?: string }
interface FakePrimitive { attached?: (param: unknown) => void; paneViews?: () => { renderer: () => { draw: (target: unknown) => void } | null }[] }
interface Fake { type: string; pane: number; options: Record<string, unknown>; data: Row[]; sets: number; levels: number[]; primitives: FakePrimitive[] }
let series: Fake[] = []
let heights: number[] = []

const chart = {
  addSeries: (type: string, options: Record<string, unknown>, pane: number) => {
    const fake: Fake = { type, pane, options, data: [], sets: 0, levels: [], primitives: [] }
    const api = {
      fake,
      setData: (data: Row[]) => { fake.data = [...data]; fake.sets++ },
      update: (row: Row) => {
        if (fake.data.at(-1)?.time === row.time) fake.data.pop()
        fake.data.push(row)
      },
      createPriceLine: ({ price }: { price: number }) => { fake.levels.push(price) },
      attachPrimitive: (p: FakePrimitive) => { fake.primitives.push(p); p.attached?.({ requestUpdate: () => undefined }) },
      priceToCoordinate: (price: number) => 100 - price,
    }
    series.push(fake)
    return api
  },
  removeSeries: (api: { fake: Fake }) => { series = series.filter((s) => s !== api.fake) },
  panes: () => Array.from({ length: 1 + Math.max(0, ...series.map((s) => s.pane)) }, (_, i) => ({ setStretchFactor: (f: number) => { heights[i] = f } })),
  timeScale: () => ({ logicalToCoordinate: (i: number) => i * 10, getVisibleLogicalRange: () => ({ from: -5, to: 200 }) }),
} as unknown as IChartApi

const decimals = { price: 1, quantity: 3 }
const bars = (...closes: number[]): PriceBar[] => closes.map((close, i) => ({ time: i * 60, open: close, high: close + 1, low: close - 1, close, volume: 1 }))
const layerOf = (...kinds: IndicatorKind[]) => new IndicatorLayer(chart, kinds.map((k) => create(k, [])), decimals)

beforeEach(() => {
  series = []
  heights = []
})

test('averages lie on the prices, and each other indicator has a chart below', () => {
  layerOf('ma', 'rsi', 'bollinger', 'macd')
  expect(series.map((s) => [s.type, s.pane])).toEqual([
    ['line', 0], ['line', 1], ['line', 0], ['line', 0], ['line', 0], ['columns', 2], ['line', 2], ['line', 2],
  ])
  expect(heights).toEqual([3, 1, 1])
})

test('numbers have as many digits as they need', () => {
  layerOf('ma', 'atr', 'rsi', 'cvd')
  expect(series.map((s) => (s.options.priceFormat as { precision: number }).precision)).toEqual([1, 2, 2, 3])
})

test('a new candle changes only the end of a line', () => {
  const layer = new IndicatorLayer(chart, [{ ...create('ma', []), inputs: { length: 2, source: 'close' } }], decimals)
  layer.draw(bars(1, 3), 0)
  expect(series[0]?.data).toEqual([{ time: 0 }, { time: 60, value: 2 }])
  layer.draw(bars(1, 5), 1)
  layer.draw(bars(1, 5, 7), 1)
  expect(series[0]?.data).toEqual([{ time: 0 }, { time: 60, value: 3 }, { time: 120, value: 6 }])
  expect(series[0]?.sets).toBe(1)
})

test('RSI always shows its two dashed lines', () => {
  layerOf('rsi')
  expect(series[0]?.levels).toEqual([70, 30])
  const range = series[0]?.options.autoscaleInfoProvider as (original: () => unknown) => unknown
  expect(range(() => ({ priceRange: { minValue: 45, maxValue: 90 } }))).toEqual({ priceRange: { minValue: 30, maxValue: 90 } })
  expect(range(() => null)).toBeNull()
})

test('the histogram is green above zero, red below, and pale while it shrinks', () => {
  const layer = new IndicatorLayer(chart, [{ ...create('macd', []), inputs: { fast: 1, slow: 2, signal: 1, source: 'close' } }], decimals)
  layer.draw(bars(1, 2, 5, 9), 0)
  expect(series[0]?.data.slice(1).map((r) => r.value)).toEqual([0, 0, 0]) // The signal is the same line here.
  const { histogramColor } = IndicatorLayer
  expect(new Set([histogramColor(2, 1), histogramColor(1, 2), histogramColor(-2, -1), histogramColor(-1, -2)]).size).toBe(4)
  expect(histogramColor(2, 1).startsWith('#2ebd85') && histogramColor(-2, -1).startsWith('#f6637a')).toBe(true)
  expect(histogramColor(1, null)).toBe(histogramColor(2, 1))
})

test('SuperTrend leaves a gap where it changes sides', () => {
  const layer = new IndicatorLayer(chart, [{ ...create('supertrend', []), inputs: { length: 1, factor: 1 } }], decimals)
  const trend = [[10, 8, 9], [12, 11, 12], [13, 12, 12.5], [12, 10, 11]].map(([high = 0, low = 0, close = 0], i) => ({ time: i * 60, open: close, high, low, close, volume: 1 }))
  layer.draw(trend.slice(0, 3), 0)
  layer.draw(trend, 2)
  // The color of a point is the color of the line after it.
  expect(series[0]?.data).toEqual([{ time: 0 }, { time: 60, value: 8.5 }, { time: 120, value: 11.5, color: 'transparent' }, { time: 180 }])
  expect(series[1]?.data).toEqual([{ time: 0, value: 11, color: 'transparent' }, { time: 60 }, { time: 120 }, { time: 180, value: 13.5 }])
})

test('the space between the Bollinger Bands is filled', () => {
  const layer = new IndicatorLayer(chart, [{ ...create('bollinger', []), inputs: { length: 2, factor: 1, source: 'close' } }], decimals)
  layer.draw(bars(10, 20, 40), 0)
  const canvas = fakeCanvas()
  for (const view of series.flatMap((s) => s.primitives).flatMap((p) => p.paneViews?.() ?? []))
    view.renderer()?.draw({ useMediaCoordinateSpace: (f: (scope: unknown) => void) => { f({ context: canvas.context }) } })
  // First along the upper band, and then back along the lower one.
  expect([...canvas.named('moveTo'), ...canvas.named('lineTo')].map((c) => c.args)).toEqual([[10, 80], [20, 60], [20, 80], [10, 90]])
  expect(canvas.named('fill')).toHaveLength(1)
})

test('nothing stays behind', () => {
  const layer = layerOf(...(Object.keys(INDICATORS) as IndicatorKind[]))
  expect(series.length).toBeGreaterThan(8)
  layer.destroy()
  expect(series).toEqual([])
})

test('indicators on the prices can stay out of the scale, but not those with their own chart', () => {
  new IndicatorLayer(chart, [create('ma', []), create('rsi', [])], decimals, true)
  const scaling = (kind: number) => series[kind]?.options.autoscaleInfoProvider as ((original: () => unknown) => unknown) | undefined
  const info = () => ({ priceRange: { minValue: 40, maxValue: 60 } })
  expect(scaling(0)?.(info)).toBeNull()
  expect(scaling(1)?.(info)).not.toBeNull()
  series = []
  new IndicatorLayer(chart, [create('ma', [])], decimals)
  expect(scaling(0)).toBeUndefined()
})
