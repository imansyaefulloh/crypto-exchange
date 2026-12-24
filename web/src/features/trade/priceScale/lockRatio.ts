import type { Surface } from '../onChart/TradesOnChart'

/**
 * Keeps the shape of the candles: when somebody zooms the time, the prices zoom
 * by the same factor. Returns a function that ends it.
 */
export function lockRatio(surface: Surface): () => void {
  const { chart, series } = surface
  const time = chart.timeScale()
  /** The price of one pixel times the width of one bar. */
  let ratio: number | null = null
  let frame = 0

  const height = () => chart.paneSize().height
  const pricePerPixel = () => {
    const [top, bottom] = [series.coordinateToPrice(0), series.coordinateToPrice(height())]
    return top === null || bottom === null || height() === 0 ? null : Math.abs(Number(top) - Number(bottom)) / height()
  }
  const barWidth = () => {
    const range = time.getVisibleLogicalRange()
    return range && range.to > range.from ? time.width() / (range.to - range.from) : null
  }
  const follow = () => {
    const [now, width] = [pricePerPixel(), barWidth()]
    const range = series.priceScale().getVisibleRange()
    if (ratio === null || !now || !width || !range) return
    const factor = ratio / width / now
    // Moving sideways changes nothing, except for rounding.
    if (Math.abs(factor - 1) < 1e-4) return
    const middle = (range.from + range.to) / 2
    const half = ((range.to - range.from) / 2) * factor
    series.priceScale().setVisibleRange({ from: middle - half, to: middle + half })
  }
  // A new chart has its prices only after it was painted, which can be one frame after ours.
  const begin = (framesToWait: number) => {
    frame = requestAnimationFrame(() => {
      const [now, width] = [pricePerPixel(), barWidth()]
      if (framesToWait > 0 || !now || !width) {
        begin(Math.max(0, framesToWait - 1))
        return
      }
      ratio = now * width
      series.priceScale().setAutoScale(false)
    })
  }
  begin(1)

  time.subscribeVisibleLogicalRangeChange(follow)
  const pane = chart.panes()[0]?.getHTMLElement()
  const observer = pane ? new ResizeObserver(follow) : null
  if (pane) observer?.observe(pane)
  const allowDragging = (price: boolean) => {
    chart.applyOptions({ handleScale: { axisPressedMouseMove: { price }, axisDoubleClickReset: { price } } })
  }
  allowDragging(false)
  return () => {
    cancelAnimationFrame(frame)
    observer?.disconnect()
    if (surface.removed) return
    time.unsubscribeVisibleLogicalRangeChange(follow)
    allowDragging(true)
  }
}
