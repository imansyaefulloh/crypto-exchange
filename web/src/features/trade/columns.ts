import {
  customSeriesDefaultOptions,
  type CustomData,
  type CustomSeriesWhitespaceData,
  type ICustomSeriesPaneRenderer,
  type ICustomSeriesPaneView,
  type PaneRendererCustomData,
  type PriceToCoordinateConverter,
  type Time,
} from 'lightweight-charts'
import type { PriceBar } from './priceBars'

export type Column = Omit<PriceBar, 'time'> & CustomData

/** Draws Kagi and Point & Figure, which the chart library doesn't know. */
export class ColumnView implements ICustomSeriesPaneView<Time, Column> {
  private data: PaneRendererCustomData<Time, Column> | null = null

  constructor(
    private readonly rising: string,
    private readonly falling: string,
  ) {}

  renderer(): ICustomSeriesPaneRenderer {
    return {
      draw: (target, priceToCoordinate) => {
        const { data } = this
        if (!data?.visibleRange) return
        const { from, to } = data.visibleRange
        const bars = data.bars.slice(Math.max(0, from), to)
        const next = data.bars[to]
        target.useMediaCoordinateSpace(({ context }) => {
          context.save()
          bars.forEach(({ x, originalData: column }, i) => {
            if (column.box) this.paintBoxes(context, column, column.box, x, data.barSpacing, priceToCoordinate)
            else this.paintKagi(context, column, x, (bars[i + 1] ?? next)?.x, priceToCoordinate)
          })
          context.restore()
        })
      },
    }
  }

  update(data: PaneRendererCustomData<Time, Column>) {
    this.data = data
  }

  priceValueBuilder({ high, low, close }: Column) {
    return [high, low, close]
  }

  isWhitespace(data: Column | CustomSeriesWhitespaceData<Time>): data is CustomSeriesWhitespaceData<Time> {
    return !('close' in data)
  }

  defaultOptions() {
    return customSeriesDefaultOptions
  }

  /** Down or up to the turn, then with the other width, and on to the next column. */
  private paintKagi(ctx: CanvasRenderingContext2D, column: Column, x: number, nextX: number | undefined, priceToCoordinate: PriceToCoordinateConverter) {
    const y = (price: number) => priceToCoordinate(price) ?? 0
    const line = (thick: boolean, fromY: number, toX: number, toY: number) => {
      ctx.strokeStyle = thick ? this.rising : this.falling
      ctx.lineWidth = thick ? 3 : 1
      ctx.lineCap = 'square'
      ctx.beginPath()
      ctx.moveTo(x, fromY)
      ctx.lineTo(toX, toY)
      ctx.stroke()
    }
    const begins = column.thick ?? false
    const ends = column.turn === undefined ? begins : !begins
    if (column.turn !== undefined) line(begins, y(column.open), x, y(column.turn))
    line(ends, y(column.turn ?? column.open), x, y(column.close))
    if (nextX !== undefined) line(ends, y(column.close), nextX, y(column.close))
  }

  private paintBoxes(ctx: CanvasRenderingContext2D, column: Column, box: number, x: number, spacing: number, priceToCoordinate: PriceToCoordinateConverter) {
    const { open, close, high, low } = column
    const rises = close > open
    ctx.strokeStyle = rises ? this.rising : this.falling
    ctx.lineWidth = 1.5
    // Half of a letter, with a small gap to its neighbors.
    const width = spacing * 0.4
    const height = Math.abs((priceToCoordinate(low) ?? 0) - (priceToCoordinate(low + box) ?? 0)) * 0.42
    const count = Math.round((high - low) / box)
    for (let i = 0; i <= count; i++) {
      const y = priceToCoordinate(high - i * box) ?? 0
      ctx.beginPath()
      if (rises) {
        ctx.moveTo(x - width, y - height)
        ctx.lineTo(x + width, y + height)
        ctx.moveTo(x - width, y + height)
        ctx.lineTo(x + width, y - height)
      } else {
        ctx.ellipse(x, y, width, height, 0, 0, 2 * Math.PI)
      }
      ctx.stroke()
    }
  }
}
