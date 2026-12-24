import type { IChartApi, ISeriesApi, Logical, SeriesType } from 'lightweight-charts'
import type { Bar, View } from './types'

// The chart counts bars from 0, and a time without trades has no bar. So a time
// becomes a place in this list. Between two bars, it's a fraction, and before
// and after all of them, we continue in steps of one bar's length.

/** The number of the newest bar that isn't later. -1 when all are later. */
function lastBefore(bars: Bar[], time: number): number {
  let low = 0
  let high = bars.length
  while (low < high) {
    const middle = (low + high) >> 1
    if ((bars[middle]?.time ?? 0) <= time) low = middle + 1
    else high = middle
  }
  return low - 1
}

export function indexOfTime(bars: Bar[], time: number, length: number): number {
  const i = lastBefore(bars, time)
  const before = bars[i]
  const after = bars[i + 1]
  if (!before) return after ? (time - after.time) / length : time / length
  return i + (time - before.time) / (after ? after.time - before.time : length)
}

export function timeOfIndex(bars: Bar[], index: number, length: number): number {
  const first = bars[0]
  const last = bars.at(-1)
  if (!first || !last) return index * length
  if (index <= 0) return first.time + index * length
  if (index >= bars.length - 1) return last.time + (index - bars.length + 1) * length
  const before = bars[Math.floor(index)] ?? first
  const after = bars[Math.floor(index) + 1] ?? last
  return before.time + (index % 1) * (after.time - before.time)
}

export interface ChartParts {
  chart: IChartApi
  series: ISeriesApi<SeriesType>
  /** How long a bar is, in seconds. */
  length: number
  tick: number
  formatPrice: (price: number) => string
}

export type ChartView = View & { indexAt: (x: number) => number; timeOf: (index: number) => number; indexOf: (time: number) => number }

/** The chart at this moment. Null while it has nothing to show. */
export function viewOf({ chart, series, length, tick, formatPrice }: ChartParts, bars: Bar[]): ChartView | null {
  const scale = chart.timeScale()
  const zero = scale.logicalToCoordinate(0 as Logical)
  const one = scale.logicalToCoordinate(1 as Logical)
  if (bars.length === 0 || zero === null || one === null || one === zero) return null
  if (series.priceToCoordinate(bars[0]?.close ?? 0) === null) return null
  const spacing = one - zero
  const indexOf = (time: number) => indexOfTime(bars, time, length)
  const timeOf = (index: number) => timeOfIndex(bars, index, length)
  const indexAt = (x: number) => (x - zero) / spacing
  return {
    width: scale.width(),
    height: chart.paneSize().height,
    x: (time) => zero + indexOf(time) * spacing,
    y: (price) => series.priceToCoordinate(price) ?? 0,
    timeAt: (x) => timeOf(indexAt(x)),
    priceAt: (y) => series.coordinateToPrice(y) ?? 0,
    bars,
    barsBetween: (from, to) => Math.round(indexOf(to)) - Math.round(indexOf(from)),
    formatPrice,
    tick,
    indexAt,
    indexOf,
    timeOf,
  }
}
