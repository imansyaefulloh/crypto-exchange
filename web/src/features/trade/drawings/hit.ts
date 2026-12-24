import type { Pixel, Shape } from './types'

/** How far from a line a click still counts, in pixels. */
const NEAR = 6

export function distanceToLine(p: Pixel, a: Pixel, b: Pixel): number {
  const dx = b.x - a.x
  const dy = b.y - a.y
  const length = dx * dx + dy * dy
  const t = length === 0 ? 0 : Math.max(0, Math.min(1, ((p.x - a.x) * dx + (p.y - a.y) * dy) / length))
  return Math.hypot(p.x - a.x - t * dx, p.y - a.y - t * dy)
}

/** Counts how often a line to the right crosses the edge. Inside, it's an odd number. */
function isInside(p: Pixel, points: Pixel[]): boolean {
  let inside = false
  points.forEach((a, i) => {
    const b = points[(i + 1) % points.length] ?? a
    if (a.y > p.y !== b.y > p.y && p.x < ((b.x - a.x) * (p.y - a.y)) / (b.y - a.y) + a.x) inside = !inside
  })
  return inside
}

const isNearPath = (p: Pixel, points: Pixel[], near: number) =>
  points.some((a, i) => {
    const b = points[i + 1]
    return b !== undefined && distanceToLine(p, a, b) <= near
  })

export function isHit(shapes: Shape[], p: Pixel): boolean {
  return shapes.some((s) => {
    if (s.type === 'label' || s.hit === false) return false
    if (s.type === 'line') return distanceToLine(p, s.from, s.to) <= NEAR
    if (s.type === 'path') return isNearPath(p, s.points, Math.max(NEAR, s.width / 2))
    if (s.fill && isInside(p, s.points)) return true
    const [first] = s.points
    return first !== undefined && isNearPath(p, [...s.points, first], NEAR)
  })
}
