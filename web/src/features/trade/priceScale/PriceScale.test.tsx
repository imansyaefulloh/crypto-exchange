import { act, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ISeriesPrimitiveAxisView } from 'lightweight-charts'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { Surface } from '../onChart/TradesOnChart'
import { PriceScale } from './PriceScale'
import type { ScaleSettings } from './scale'

const off: ScaleSettings = { locked: false, priceOnly: false, inverted: false, countdown: false }

/** 200 pixels high and 600 wide, with 100 bars and prices from 100 to 200. */
let range = { from: 100, to: 200 }
let logical = { from: 0, to: 100 }
let auto = true
let inverted = false
let dragging: unknown
let moved = () => { /* set by the component */ }
let views: readonly ISeriesPrimitiveAxisView[] = []

function surface(): Surface {
  const scale = {
    options: () => ({ autoScale: auto }),
    applyOptions: (o: { invertScale?: boolean }) => { inverted = o.invertScale ?? inverted },
    setAutoScale: (on: boolean) => { auto = on },
    getVisibleRange: () => range,
    setVisibleRange: (next: typeof range) => { range = next; auto = false },
  }
  const primitives: { detached?: () => void }[] = []
  return {
    removed: false,
    chart: {
      paneSize: () => ({ width: 600, height: 200 }),
      panes: () => [],
      applyOptions: (o: { handleScale: unknown }) => { dragging = o.handleScale },
      timeScale: () => ({
        width: () => 600,
        getVisibleLogicalRange: () => logical,
        subscribeVisibleLogicalRangeChange: (f: () => void) => { moved = f },
        unsubscribeVisibleLogicalRangeChange: () => { moved = () => undefined },
      }),
    },
    series: {
      priceScale: () => scale,
      priceToCoordinate: (price: number) => 200 - (price - range.from) / (range.to - range.from) * 200,
      coordinateToPrice: (y: number) => range.to - (y / 200) * (range.to - range.from),
      attachPrimitive: (p: { attached: (param: { requestUpdate: () => void }) => void; detached: () => void; priceAxisViews: () => typeof views }) => {
        primitives.push(p)
        p.attached({ requestUpdate: () => undefined })
        views = p.priceAxisViews()
      },
      detachPrimitive: (p: { detached: () => void }) => { p.detached(); views = [] },
    },
  } as unknown as Surface
}

function show(settings: Partial<ScaleSettings> = {}) {
  const onChange = vi.fn()
  const chart = surface()
  const box = document.createElement('div')
  document.body.append(box)
  const ui = (now: ScaleSettings) => <PriceScale surface={chart} box={{ current: box }} interval="1m" lastPrice={150} settings={now} onChange={onChange} />
  const { rerender } = render(ui({ ...off, ...settings }))
  return { box, onChange, change: (next: Partial<ScaleSettings>) => { rerender(ui({ ...off, ...next })) } }
}
/** The ratio is measured after the chart was painted. */
const frame = () => act(async () => { for (let i = 0; i < 3; i++) await new Promise((done) => requestAnimationFrame(done)) })
const item = (name: string) => screen.getByRole('menuitemcheckbox', { name })
const rightClick = (box: HTMLElement, clientX = 630) => fireEvent.contextMenu(box, { clientX, clientY: 50 })

beforeEach(() => {
  range = { from: 100, to: 200 }
  logical = { from: 0, to: 100 }
  auto = true
  inverted = false
  dragging = undefined
  views = []
})
afterEach(() => { vi.useRealTimers() })

test('a right click on the prices opens the menu, but not one on the candles', () => {
  const { box } = show()
  // False means that the menu of the browser stays closed.
  expect(rightClick(box, 300)).toBe(true)
  expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  expect(rightClick(box)).toBe(false)
  expect(screen.getAllByRole('menuitemcheckbox').map((i) => i.textContent)).toEqual([
    'Auto (fits data to screen)', 'Lock price to bar ratio', 'Scale price chart only', 'Invert scale', 'Countdown to bar close',
  ])
  expect(item('Auto (fits data to screen)')).toBeChecked()
  expect(item('Invert scale')).not.toBeChecked()
})

test('a button opens the same menu for a finger or a keyboard', async () => {
  const { onChange } = show()
  screen.getByRole('button', { name: 'Price scale' }).focus()
  await userEvent.keyboard('{Enter}')
  expect(item('Auto (fits data to screen)')).toHaveFocus()
  await userEvent.keyboard('{ArrowDown}{ArrowDown}{Enter}')
  expect(onChange).toHaveBeenCalledWith({ ...off, priceOnly: true })
  expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Price scale' })).toHaveFocus()
})

test('Escape and a click elsewhere close the menu', async () => {
  const { box } = show()
  rightClick(box)
  await userEvent.keyboard('{Escape}')
  expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  rightClick(box)
  await userEvent.click(document.body)
  expect(screen.queryByRole('menu')).not.toBeInTheDocument()
})

test('Auto can be turned off and on, also after somebody has dragged the prices', async () => {
  const { box } = show()
  rightClick(box)
  await userEvent.click(item('Auto (fits data to screen)'))
  expect(auto).toBe(false)
  rightClick(box)
  expect(item('Auto (fits data to screen)')).not.toBeChecked()
  await userEvent.click(item('Auto (fits data to screen)'))
  expect(auto).toBe(true)
})

test('the scale can be inverted and turned back', () => {
  const { change } = show({ inverted: true })
  expect(inverted).toBe(true)
  change({})
  expect(inverted).toBe(false)
})

test('a locked ratio zooms the prices together with the time', async () => {
  const { change } = show({ locked: true })
  await frame()
  expect(auto).toBe(false)
  // Twice as many bars in the same width need twice the prices, around the same middle.
  logical = { from: -100, to: 100 }
  act(() => { moved() })
  expect(range.from).toBeCloseTo(50)
  expect(range.to).toBeCloseTo(250)
  // Moving sideways changes nothing.
  logical = { from: 0, to: 200 }
  act(() => { moved() })
  expect(range.to - range.from).toBeCloseTo(200)
  // The price axis alone can't be dragged, because that would change the ratio.
  expect(dragging).toMatchObject({ axisPressedMouseMove: { price: false }, axisDoubleClickReset: { price: false } })
  change({})
  expect(dragging).toMatchObject({ axisPressedMouseMove: { price: true }, axisDoubleClickReset: { price: true } })
})

test('Auto and a locked ratio exclude each other', async () => {
  const { box, onChange } = show({ locked: true })
  await frame()
  rightClick(box)
  expect(item('Auto (fits data to screen)')).not.toBeChecked()
  await userEvent.click(item('Auto (fits data to screen)'))
  expect(onChange).toHaveBeenCalledWith(off)
  expect(auto).toBe(true)
})

test('the countdown is below the price, and counts every second', () => {
  vi.useFakeTimers({ now: Date.UTC(2026, 0, 2, 12, 0, 48) })
  const { change } = show({ countdown: true })
  expect(views).toHaveLength(1)
  expect(views[0]?.text()).toBe('00:12')
  expect(views[0]?.coordinate()).toBeGreaterThan(100)
  vi.advanceTimersByTime(3000)
  expect(views[0]?.text()).toBe('00:09')
  vi.advanceTimersByTime(10_000)
  expect(views[0]?.text()).toBe('00:59') // The next candle, even if nobody has traded yet.
  change({})
  expect(views).toHaveLength(0)
  expect(vi.getTimerCount()).toBe(0)
})
