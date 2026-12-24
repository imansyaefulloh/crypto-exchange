import type { Bar, Drawing, Shape, State, Tool, View } from './types'

/**
 * A simple chart for tests: one pixel is one second and one USDT. x(100) is
 * 100, and y(100) is 400, because prices grow upwards. A bar lasts 10 seconds.
 */
export function testView(changes: Partial<View> = {}): View {
  const bars: Bar[] = Array.from({ length: 50 }, (_, i) => ({ time: i * 10, open: 100, high: 120, low: 90, close: 110, volume: 2 }))
  return {
    width: 600,
    height: 500,
    x: (time) => time,
    y: (price) => 500 - price,
    timeAt: (x) => x,
    priceAt: (y) => 500 - y,
    bars,
    barsBetween: (from, to) => Math.round((to - from) / 10),
    formatPrice: (price) => price.toFixed(1),
    tick: 0.1,
    ...changes,
  }
}

export const IDLE: State = { selected: false, drafting: false }

/** The shapes of a drawing, only those of one type. */
export function shapesOf<T extends Shape['type']>(tool: Tool, points: Drawing['points'], type: T, view = testView(), state = IDLE) {
  return tool.shapes(points, view, state).filter((s): s is Extract<Shape, { type: T }> => s.type === type)
}
