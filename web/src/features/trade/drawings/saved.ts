import { TOOLS } from './tools'
import type { Drawing, Point } from './types'

const isPoint = (p: unknown): p is Point =>
  typeof p === 'object' && p !== null && 'time' in p && 'price' in p && Number.isFinite(p.time) && Number.isFinite(p.price)

function isDrawing(d: unknown): d is Drawing {
  if (typeof d !== 'object' || d === null || !('id' in d) || !('kind' in d) || !('points' in d)) return false
  return typeof d.id === 'string' && typeof d.kind === 'string' && Object.hasOwn(TOOLS, d.kind) && Array.isArray(d.points) && d.points.length > 0 && d.points.every(isPoint)
}

/** Reads the drawings that the browser remembers, without the ones we don't understand. */
export function parseDrawings(text: string | null): Drawing[] {
  try {
    const all: unknown = JSON.parse(text ?? '[]')
    return Array.isArray(all) ? all.filter(isDrawing) : []
  } catch {
    return []
  }
}

/** Fewer digits, because a brush has many points. The price keeps 8, enough for every market. */
export const writeDrawings = (drawings: Drawing[]) =>
  JSON.stringify(drawings, (key, value: unknown) =>
    typeof value !== 'number' ? value : key === 'time' ? Math.round(value) : Number(value.toFixed(8)),
  )
