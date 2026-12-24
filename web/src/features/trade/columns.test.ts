import { expect, test } from 'vitest'
import { fakeCanvas } from '../../test/canvas'
import { ColumnView, type Column } from './columns'

const column = (open: number, close: number, more: Partial<Column> = {}): Column =>
  ({ time: 0, open, close, high: Math.max(open, close), low: Math.min(open, close), ...more }) as Column

/** One pixel is one USDT, and the bars are 20 pixels wide. */
function draw(columns: Column[], visible = { from: 0, to: columns.length }) {
  const view = new ColumnView('green', 'red')
  const canvas = fakeCanvas()
  view.update({ bars: columns.map((originalData, i) => ({ x: i * 20, time: i, originalData, barColor: '' })), barSpacing: 20, visibleRange: visible, conflationFactor: 1 } as never)
  view.renderer().draw({ useMediaCoordinateSpace: (f: (scope: unknown) => void) => { f({ context: canvas.context }) } } as never, ((price: number) => 500 - price) as never, false)
  return canvas
}
const lines = (canvas: ReturnType<typeof fakeCanvas>) =>
  canvas.named('lineTo').map((to) => {
    const from = canvas.calls[canvas.calls.indexOf(to) - 1]
    return [from?.args, to.args, to.strokeStyle, to.lineWidth]
  })

test('Kagi is one line, thick and green or thin and red, that can change on its way', () => {
  expect(lines(draw([column(100, 200, { thick: true }), column(200, 50, { thick: true, turn: 100 })]))).toEqual([
    [[0, 400], [0, 300], 'green', 3],
    [[0, 300], [20, 300], 'green', 3], // to the next column
    [[20, 300], [20, 400], 'green', 3],
    [[20, 400], [20, 450], 'red', 1],
  ])
})

test('Point & Figure draws one X or O for every box', () => {
  const canvas = draw([column(100, 120, { box: 10 }), column(110, 80, { box: 10 })])
  expect(canvas.named('lineTo')).toHaveLength(6) // 3 X with 2 lines each
  expect(canvas.named('ellipse').map((c) => c.args.slice(0, 2))).toEqual([[20, 390], [20, 400], [20, 410], [20, 420]])
  expect(canvas.named('ellipse')[0]?.strokeStyle).toBe('red')
})

test('only what is in sight is drawn', () => {
  expect(draw([column(1, 2, { box: 1 }), column(2, 1, { box: 1 })], { from: 1, to: 2 }).named('lineTo')).toEqual([])
  const view = new ColumnView('green', 'red')
  expect(() => { view.renderer().draw({} as never, (() => 0) as never, false) }).not.toThrow()
})

test('the price axis uses the whole column, and its last price', () => {
  const view = new ColumnView('green', 'red')
  expect(view.priceValueBuilder(column(100, 80))).toEqual([100, 80, 80])
  expect(view.isWhitespace(column(1, 2))).toBe(false)
  expect(view.isWhitespace({ time: 0 as never })).toBe(true)
})
