import type { IChartApi, ISeriesApi, ISeriesPrimitive, Logical, SeriesAttachedParameter, SeriesType, Time } from 'lightweight-charts'
import type { Values } from './math'

/** Fills the space between two lines, which the chart library can't do. */
export class Band implements ISeriesPrimitive<Time> {
  private upper: Values = []
  private lower: Values = []
  private repaint: () => void = () => undefined

  constructor(
    private readonly chart: IChartApi,
    private readonly series: ISeriesApi<SeriesType>,
    private readonly color: string,
  ) {}

  attached(param: SeriesAttachedParameter<Time>) {
    this.repaint = param.requestUpdate
  }

  set(upper: Values, lower: Values) {
    this.upper = upper
    this.lower = lower
    this.repaint()
  }

  private readonly views = [
    {
      zOrder: () => 'bottom' as const,
      renderer: () => ({
        draw: (target: { useMediaCoordinateSpace: (f: (scope: { context: CanvasRenderingContext2D }) => void) => void }) => {
          target.useMediaCoordinateSpace(({ context }) => { this.paint(context) })
        },
      }),
    },
  ]

  paneViews() {
    return this.views
  }

  private paint(context: CanvasRenderingContext2D) {
    const range = this.chart.timeScale().getVisibleLogicalRange()
    if (!range) return
    const from = Math.max(0, Math.floor(range.from))
    const edge = (values: Values) =>
      values.slice(from, Math.ceil(range.to) + 1).flatMap((value, i) => {
        const x = this.chart.timeScale().logicalToCoordinate((from + i) as Logical)
        const y = value === null ? null : this.series.priceToCoordinate(value)
        return x === null || y === null ? [] : [{ x, y }]
      })
    const [first, ...rest] = [...edge(this.upper), ...edge(this.lower).reverse()]
    if (!first) return
    context.beginPath()
    context.moveTo(first.x, first.y)
    for (const p of rest) context.lineTo(p.x, p.y)
    context.closePath()
    context.fillStyle = this.color
    context.fill()
  }
}
