import { expect, test } from 'vitest'
import { fakeCanvas } from '../../../test/canvas'
import { BLUE } from './colors'
import { paint, paintHandles } from './paint'
import type { Shape } from './types'

const pane = { width: 300, height: 200, fontSize: 10, fontFamily: 'sans' }
const at = (x: number, y: number) => ({ x, y })
function draw(shape: Shape) {
  const canvas = fakeCanvas()
  paint(canvas.context, [shape], pane)
  return canvas
}
const args = (canvas: ReturnType<typeof fakeCanvas>, name: string) => canvas.named(name).map((c) => c.args)

test('a line has its color, its width, and dashes on request', () => {
  const plain = draw({ type: 'line', from: at(1, 2), to: at(3, 4), color: 'red' })
  expect(args(plain, 'moveTo')).toEqual([[1, 2]])
  expect(args(plain, 'lineTo')).toEqual([[3, 4]])
  expect(plain.named('stroke')[0]).toMatchObject({ strokeStyle: 'red', lineWidth: 2 })
  expect(args(plain, 'setLineDash')).toEqual([])
  expect(args(draw({ type: 'line', from: at(1, 2), to: at(3, 4), color: 'red', dashed: true }), 'setLineDash')).toEqual([[[6, 6]]])
})

test('the head of an arrow points to its end, and is never dashed', () => {
  const canvas = draw({ type: 'line', from: at(0, 50), to: at(100, 50), color: 'red', arrow: true, dashed: true })
  expect(canvas.named('stroke')).toHaveLength(2)
  expect(args(canvas, 'setLineDash').at(-1)).toEqual([[]])
  const [[x1, y1], tip, [x2, y2]] = [args(canvas, 'moveTo')[1], ...args(canvas, 'lineTo').slice(1)] as [number, number][] as [[number, number], [number, number], [number, number]]
  expect(tip).toEqual([100, 50])
  expect(x1).toBeLessThan(100)
  expect(x2).toBeCloseTo(x1)
  expect(y1 + y2).toBeCloseTo(100) // One on each side.
})

test('a path is smooth, and goes through its first and last point', () => {
  const canvas = draw({ type: 'path', points: [at(0, 0), at(10, 20), at(20, 0), at(30, 20)], color: 'red', width: 5 })
  expect(args(canvas, 'moveTo')).toEqual([[0, 0]])
  expect(args(canvas, 'quadraticCurveTo')).toEqual([[10, 20, 15, 10], [20, 0, 25, 10]])
  expect(args(canvas, 'lineTo')).toEqual([[30, 20]])
  expect(canvas.named('stroke')).toMatchObject([{ strokeStyle: 'red', lineWidth: 5 }]) // One stroke, so transparent colors don't add up.
  expect(draw({ type: 'path', points: [], color: 'red', width: 5 }).named('moveTo')).toEqual([])
})

test('an area is closed, and has a fill, an edge, or both', () => {
  const points = [at(0, 0), at(10, 0), at(10, 10)]
  const both = draw({ type: 'polygon', points, fill: 'red', stroke: 'blue', width: 3 })
  expect(both.named('closePath')).toHaveLength(1)
  expect(both.named('fill')).toMatchObject([{ fillStyle: 'red' }])
  expect(both.named('stroke')).toMatchObject([{ strokeStyle: 'blue', lineWidth: 3 }])
  expect(draw({ type: 'polygon', points, fill: 'red' }).named('stroke')).toEqual([])
  expect(draw({ type: 'polygon', points, stroke: 'red' }).named('fill')).toEqual([])
})

const label = (more: Partial<Extract<Shape, { type: 'label' }>>): Shape => ({ type: 'label', at: at(150, 100), lines: ['1234567890'], color: 'white', background: 'red', ...more })
/** Left, top, width, and height. The text is 60 wide, with a padding of 5. */
const box = (shape: Shape) => args(draw(shape), 'roundRect')[0]?.slice(0, 4)

test('a label lies at the asked side of its place', () => {
  expect(box(label({}))).toEqual([115, 90.75, 70, 18.5])
  expect(box(label({ align: 'left' }))?.[0]).toBe(150)
  expect(box(label({ align: 'right' }))?.[0]).toBe(80)
  expect(box(label({ side: 'above' }))?.[1]).toBe(76.5)
  expect(box(label({ side: 'below' }))?.[1]).toBe(105)
  expect(box(label({ lines: ['1', '2', '3'] }))?.[3]).toBe(45.5)
})

test('a label can stay inside of the pane', () => {
  expect(box(label({ at: at(0, 0), keepInside: true }))?.slice(0, 2)).toEqual([2, 2])
  expect(box(label({ at: at(300, 200), keepInside: true }))?.slice(0, 2)).toEqual([228, 179.5])
  expect(box(label({ at: at(0, 0) }))?.[0]).toBe(-35)
})

test('a label writes its lines below each other, also without a background', () => {
  const canvas = draw(label({ lines: ['a', 'b'], background: undefined }))
  expect(canvas.named('roundRect')).toEqual([])
  expect(canvas.named('fillText').map((c) => [c.args[0], c.fillStyle])).toEqual([['a', 'white'], ['b', 'white']])
  const [a, b] = args(canvas, 'fillText') as [string, number, number][]
  expect((b?.[2] ?? 0) - (a?.[2] ?? 0)).toBeCloseTo(13.5)
})

test('handles are round, and gray when they are locked', () => {
  for (const [locked, color] of [[false, BLUE], [true, '#929aa5']] as const) {
    const canvas = fakeCanvas()
    paintHandles(canvas.context, [at(1, 2), at(3, 4)], locked)
    expect(args(canvas, 'arc').map((a) => a.slice(0, 2))).toEqual([[1, 2], [3, 4]])
    expect(canvas.named('stroke').every((c) => c.strokeStyle === color)).toBe(true)
  }
})
