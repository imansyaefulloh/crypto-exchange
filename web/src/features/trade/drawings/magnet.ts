import type { Bar, Magnet, Pixel } from './types'

/** How near the weak magnet pulls, in pixels. The strong one always does. */
const WEAK = 25

/** The open, high, low, or close that the magnet pulls to, or null. */
export function pull(magnet: Magnet, bar: Bar | undefined, pointer: Pixel, y: (price: number) => number): number | null {
  if (magnet === 'off' || !bar) return null
  const distance = (price: number) => Math.abs(y(price) - pointer.y)
  const nearest = [bar.open, bar.high, bar.low, bar.close].reduce((a, b) => (distance(b) < distance(a) ? b : a))
  return magnet === 'strong' || distance(nearest) <= WEAK ? nearest : null
}
