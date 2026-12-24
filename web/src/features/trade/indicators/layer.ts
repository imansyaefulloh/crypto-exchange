import { HistogramSeries, LineSeries, LineStyle, type AutoscaleInfo, type IChartApi, type ISeriesApi, type UTCTimestamp } from 'lightweight-charts'
import type { PriceBar } from '../priceBars'
import { Band } from './band'
import { calculate, decimalsOf, INDICATORS, isOwnChart, type Decimals, type Indicator } from './catalog'
import type { Values } from './math'

const LEVEL = '#929aa580'

interface Drawn {
  indicator: Indicator
  series: ISeriesApi<'Line' | 'Histogram'>[]
  band?: Band
}

/** Draws indicators on a chart. For other indicators or settings, destroy it and make a new one. */
export class IndicatorLayer {
  private readonly drawn: Drawn[]

  constructor(
    private readonly chart: IChartApi,
    indicators: Indicator[],
    decimals: Decimals,
    /** The prices alone decide what fits on the screen. */
    priceOnly = false,
  ) {
    let panes = 0
    this.drawn = indicators.map((indicator) => {
      const definition = INDICATORS[indicator.kind]
      const own = isOwnChart(indicator)
      if (own) panes++
      const precision = decimalsOf(indicator, decimals)
      const levels = (definition.levels ?? []).map((key) => Number(indicator.inputs[key]))
      const series = definition.lines.map((line, i) =>
        chart.addSeries(
          line.columns ? HistogramSeries : LineSeries,
          {
            color: indicator.colors[i] ?? line.color,
            ...(!line.columns && { lineWidth: 1 as const, crosshairMarkerVisible: false }),
            priceFormat: { type: 'price', precision, minMove: 10 ** -precision },
            priceLineVisible: false,
            // On the prices, more labels would only cover each other.
            lastValueVisible: own && !line.columns,
            ...(priceOnly && !own && { autoscaleInfoProvider: () => null }),
            ...(levels.length > 0 && { autoscaleInfoProvider: (original: () => AutoscaleInfo | null) => include(levels, original()) }),
          },
          own ? panes : 0,
        ),
      )
      const [first, upper] = series
      for (const price of levels) first?.createPriceLine({ price, color: LEVEL, lineWidth: 1, lineStyle: LineStyle.Dashed, axisLabelVisible: false, title: '' })
      let band: Band | undefined
      if (indicator.kind === 'bollinger' && upper) {
        band = new Band(chart, upper, `${indicator.colors[1] ?? ''}14`)
        upper.attachPrimitive(band)
      }
      return { indicator, series, band }
    })
    chart.panes().forEach((pane, i) => { pane.setStretchFactor(i === 0 ? 3 : 1) })
  }

  /** The bars before "from" are the same as last time. */
  draw(bars: PriceBar[], from: number) {
    for (const { indicator, series, band } of this.drawn) {
      const { lines, gaps } = INDICATORS[indicator.kind]
      const all = calculate(indicator, bars)
      all.forEach((values, i) => {
        const points = bars.map((_, n) => pointOf(bars, values, n, lines[i]?.columns === true, gaps === true))
        // A new gap also changes the point before it.
        if (from === 0 || gaps) series[i]?.setData(points)
        else for (const point of points.slice(from)) series[i]?.update(point)
      })
      band?.set(all[1] ?? [], all[2] ?? [])
    }
  }

  destroy() {
    for (const { series } of this.drawn) for (const s of series) this.chart.removeSeries(s)
  }

  /** Strong while the columns grow, and pale while they shrink. */
  static histogramColor(value: number, before: number | null) {
    const grows = before === null || (value >= 0 ? value >= before : value <= before)
    return (value >= 0 ? '#2ebd85' : '#f6637a') + (grows ? 'ff' : '80')
  }
}

function pointOf(bars: PriceBar[], values: Values, i: number, columns: boolean, gaps: boolean) {
  const time = bars[i]?.time as UTCTimestamp
  const value = values[i] ?? null
  if (value === null) return { time }
  if (columns) return { time, value, color: IndicatorLayer.histogramColor(value, values[i - 1] ?? null) }
  // The library connects all points. The color of one is the color of the line after it.
  return gaps && values[i + 1] === null ? { time, value, color: 'transparent' } : { time, value }
}

function include(levels: number[], info: AutoscaleInfo | null): AutoscaleInfo | null {
  if (!info?.priceRange) return info
  const { minValue, maxValue } = info.priceRange
  return { ...info, priceRange: { minValue: Math.min(minValue, ...levels), maxValue: Math.max(maxValue, ...levels) } }
}
