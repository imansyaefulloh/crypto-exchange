import type { Magnet, Pixel, Point, View } from './types'

/** How near the weak magnet pulls, in pixels. The strong one always does. */
const WEAK = 45
/** Candles are thin, so the ones beside the pointer count too. */
const BESIDE = 12

/** The open, high, low, or close that the magnet pulls the pointer to, or null. */
export function pull(magnet: Magnet, view: View & { indexAt: (x: number) => number }, pointer: Pixel): Point | null {
  if (magnet === 'off') return null
  const nearest = Math.round(view.indexAt(pointer.x))
  const from = Math.min(nearest, Math.ceil(view.indexAt(pointer.x - BESIDE)))
  const to = Math.max(nearest, Math.floor(view.indexAt(pointer.x + BESIDE)))
  let best: Point | null = null
  let distance = magnet === 'strong' ? Infinity : WEAK
  for (const bar of view.bars.slice(Math.max(0, from), Math.max(0, to + 1))) {
    for (const price of [bar.close, bar.open, bar.high, bar.low]) {
      const d = Math.hypot(view.x(bar.time) - pointer.x, view.y(price) - pointer.y)
      if (d < distance) {
        distance = d
        best = { time: bar.time, price }
      }
    }
  }
  return best
}
