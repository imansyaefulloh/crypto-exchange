/** The ways to draw prices, in the same order as on Binance. */
export const CHART_TYPES = {
  bars: 'Bars',
  candles: 'Candles',
  hollow: 'Hollow candles',
  heikinAshi: 'Heikin Ashi',
  line: 'Line',
  area: 'Area',
  baseline: 'Baseline',
  renko: 'Renko',
  lineBreak: 'Line break',
  kagi: 'Kagi',
  pointFigure: 'Point & figure',
}
export type ChartType = keyof typeof CHART_TYPES

export const parseChartType = (text: string | null): ChartType => (text !== null && Object.hasOwn(CHART_TYPES, text) ? (text as ChartType) : 'candles')
