import type { SeriesAttachedParameter, Time } from 'lightweight-charts'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { DrawingEngine, type Settings } from './engine'
import type { Bar, Drawing } from './types'

// A bar every 10 pixels and 60 seconds. One pixel is one USDT, and 500 is at the top.
const bars: Bar[] = Array.from({ length: 50 }, (_, i) => ({ time: i * 60, open: 200, high: 240, low: 180, close: 220, volume: 1 }))
const applyOptions = vi.fn()
const setCrosshairPosition = vi.fn()
const chart = {
  timeScale: () => ({ logicalToCoordinate: (i: number) => i * 10, width: () => 500 }),
  paneSize: () => ({ height: 400 }),
  applyOptions,
  setCrosshairPosition,
}
const series = { priceToCoordinate: (p: number) => 500 - p, coordinateToPrice: (y: number) => 500 - y, priceFormatter: () => ({ format: String }) }

let engine: DrawingEngine
let settings: Settings
const box = document.createElement('div')
const selected = vi.fn()

function set(changes: Partial<Settings>) {
  settings = { ...settings, ...changes }
  engine.update(settings)
}

beforeEach(() => {
  settings = { drawings: [], tool: null, magnet: 'off', locked: false, hidden: false }
  document.body.append(box)
  selected.mockClear()
  setCrosshairPosition.mockClear()
  engine = new DrawingEngine({ chart, series, length: 60, tick: 0.1, formatPrice: String } as never, box, {
    onDrawings: (drawings) => { set({ drawings }) },
    onTool: (tool) => { set({ tool }) },
    onSelect: selected,
  })
  engine.attached({ requestUpdate: () => undefined } as SeriesAttachedParameter<Time>)
  engine.setBars(bars)
  engine.update(settings)
})
afterEach(() => { engine.destroy() })

const send = (type: string, x: number, y: number, more: PointerEventInit = {}) =>
  box.dispatchEvent(new PointerEvent(type, { clientX: x, clientY: y, bubbles: true, isPrimary: true, ...more }))
const click = (x: number, y: number, more?: PointerEventInit) => { send('pointermove', x, y, more); send('pointerdown', x, y, more); send('pointerup', x, y, more) }
const drag = (from: [number, number], to: [number, number]) => { send('pointerdown', ...from); send('pointermove', ...to); send('pointerup', ...to) }
const press = (key: string, more: KeyboardEventInit = {}) => document.body.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more }))
const points = () => settings.drawings.map((d) => d.points)
const line: Drawing = { id: 'a', kind: 'trendline', points: [{ time: 600, price: 200 }, { time: 1200, price: 300 }] } // from 100,300 to 200,200

test('two clicks draw a line on the nearest bars, select it, and return to the pointer', () => {
  set({ tool: 'trendline' })
  click(102, 300)
  expect(settings.drawings).toEqual([])
  click(198, 200)
  expect(points()).toEqual([[{ time: 600, price: 200 }, { time: 1200, price: 300 }]])
  expect(settings.tool).toBeNull()
  expect(selected).toHaveBeenLastCalledWith(settings.drawings[0]?.id)
})

test('pressing, dragging, and letting go draws a line too, but a double click does not', () => {
  set({ tool: 'trendline' })
  click(100, 300)
  click(100, 300)
  expect(settings.drawings).toEqual([])
  press('Escape')
  drag([100, 300], [200, 200])
  expect(points()).toEqual([line.points])
})

test('a line can go into the future', () => {
  set({ tool: 'trendline' })
  drag([400, 300], [498, 300])
  expect(points()[0]?.[1]?.time).toBe(3000)
})

test('the chart stays while somebody draws or moves a drawing', () => {
  const canMove = () => (applyOptions.mock.lastCall?.[0] as { handleScroll: { pressedMouseMove: boolean } }).handleScroll.pressedMouseMove
  expect(canMove()).toBe(true)
  set({ tool: 'trendline' })
  expect(canMove()).toBe(false)
  set({ tool: null, drawings: [line] })
  expect(canMove()).toBe(true)
  send('pointerdown', 150, 250)
  expect(canMove()).toBe(false)
  send('pointerup', 150, 250)
  send('pointerdown', 400, 50)
  expect(canMove()).toBe(true)
})

test('a drawing moves as a whole, and by its handles', () => {
  set({ drawings: [line] })
  drag([150, 250], [170, 240])
  expect(points()).toEqual([[{ time: 720, price: 210 }, { time: 1320, price: 310 }]])
  drag([120, 290], [50, 350]) // the first point
  expect(points()).toEqual([[{ time: 300, price: 150 }, { time: 1320, price: 310 }]])
  drag([135, 270], [135, 600]) // Below a price of 0, it stays at the last good place.
  expect(points()[0]?.every((p) => p.price > 0)).toBe(true)
})

test('a locked drawing can be selected, but not changed', () => {
  for (const changes of [{ drawings: [{ ...line, locked: true }] }, { drawings: [line], locked: true }]) {
    set({ locked: false, ...changes })
    drag([150, 250], [170, 240])
    expect(points()).toEqual([line.points])
    expect(selected).toHaveBeenLastCalledWith('a')
    press('Delete')
    expect(settings.drawings).toHaveLength(1)
    press('Escape')
  }
})

test('hidden drawings are out of reach', () => {
  set({ drawings: [line], hidden: true })
  expect(engine.hitTest(150, 250)).toBeNull()
  drag([150, 250], [170, 240])
  expect(points()).toEqual([line.points])
})

test('Delete removes the selected drawing, but not while somebody types', () => {
  set({ drawings: [line] })
  click(150, 250)
  const input = document.createElement('input')
  document.body.append(input)
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Backspace', bubbles: true }))
  expect(settings.drawings).toHaveLength(1)
  press('Delete')
  expect(settings.drawings).toEqual([])
  expect(selected).toHaveBeenLastCalledWith(null)
})

test('Escape takes back the first point, and then the tool', () => {
  set({ tool: 'trendline' })
  click(100, 300)
  press('Escape')
  expect(settings.tool).toBe('trendline')
  press('Escape')
  expect(settings.tool).toBeNull()
})

test('Alt and a letter chooses a tool', () => {
  press('†', { code: 'KeyT', altKey: true })
  expect(settings.tool).toBe('trendline')
})

test('the magnet pulls to the prices of a bar', () => {
  const place = (magnet: Settings['magnet'], y: number) => {
    set({ magnet, tool: 'trendline', drawings: [] })
    drag([100, y], [300, 100])
    return points()[0]?.[0]?.price
  }
  expect(place('off', 270)).toBe(230)
  expect(place('weak', 265)).toBe(240)
  expect(place('weak', 50)).toBe(450)
  expect(place('strong', 50)).toBe(240)
})

test('the magnet also finds the candle beside the pointer', () => {
  // Only the candle at x 100 goes up to 400, and the pointer is one candle further.
  engine.setBars(bars.map((b, i) => (i === 10 ? { ...b, high: 400 } : b)))
  set({ magnet: 'weak', tool: 'trendline' })
  drag([111, 112], [300, 300])
  expect(points()[0]?.[0]).toEqual({ time: 600, price: 400 })
})

test('the crosshair shows where the magnet pulls, before the click', () => {
  const move = (x: number, y: number, buttons = 0) => box.dispatchEvent(new MouseEvent('mousemove', { clientX: x, clientY: y, buttons, bubbles: true }))
  move(100, 265)
  expect(setCrosshairPosition).not.toHaveBeenCalled()
  set({ magnet: 'weak' })
  move(100, 60) // too far away
  move(100, 265, 1) // the chart moves
  move(550, 270) // the price axis
  expect(setCrosshairPosition).not.toHaveBeenCalled()
  move(100, 265)
  expect(setCrosshairPosition).toHaveBeenCalledExactlyOnceWith(240, 600, series)
  set({ tool: 'brush' })
  move(100, 265)
  expect(setCrosshairPosition).toHaveBeenCalledOnce()
})

test('the magnet cannot put both ends at the same place', () => {
  set({ magnet: 'strong', tool: 'trendline' })
  drag([96, 266], [104, 262])
  expect(settings.drawings).toEqual([])
  expect(settings.tool).toBe('trendline')
})

test('Shift and a click measures, and nothing is saved', () => {
  click(100, 300, { shiftKey: true })
  send('pointermove', 200, 200)
  click(200, 200)
  expect(settings.drawings).toEqual([])
  expect(settings.tool).toBeNull()
  click(400, 50) // The next click only removes the measurement.
  expect(settings.drawings).toEqual([])
})

test('a brush follows the pointer and stays in the hand', () => {
  set({ tool: 'brush' })
  send('pointerdown', 100, 100)
  for (let x = 105; x <= 200; x += 5) send('pointermove', x, 100 + (x % 2) * 20)
  send('pointerup', 200, 100)
  expect(settings.drawings).toHaveLength(1)
  expect(settings.tool).toBe('brush')
  send('pointermove', 300, 300)
  expect(settings.drawings).toHaveLength(1)
})

test('clicks on the axes are not for us', () => {
  set({ tool: 'trendline' })
  click(550, 100)
  click(100, 450)
  click(200, 200)
  expect(settings.drawings).toEqual([])
})
