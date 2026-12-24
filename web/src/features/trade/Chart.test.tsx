import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, beforeEach, expect, test, vi } from 'vitest'
import { fakeApi, renderAt } from '../../test/render'
import { FakeSocket } from '../../test/socket'

// jsdom has no canvas, so we only look at what the chart is told to draw.
const drawn = vi.hoisted(() => ({ calls: [] as [kind: string, data: unknown][], removed: 0, broken: false, volume: true, crosshair: undefined as unknown, series: [] as string[], range: null as unknown }))
vi.mock('lightweight-charts', () => ({
  CandlestickSeries: 'candles',
  HistogramSeries: 'volume',
  BarSeries: 'bars',
  LineSeries: 'line',
  AreaSeries: 'area',
  BaselineSeries: 'baseline',
  customSeriesDefaultOptions: {},
  TickMarkType: { Time: 3 },
  CrosshairMode: { Normal: 0, Magnet: 1 },
  createChart: (_: unknown, options: { crosshair?: { mode?: number } }) => {
    const addSeries = (type: string) => {
      if (type !== 'volume') drawn.series.push(type)
      let last = -Infinity
      return {
        setData: (data: { time: number }[]) => {
          if (drawn.broken) throw new Error('the chart is broken')
          last = data.at(-1)?.time ?? -Infinity
          if (type !== 'volume') drawn.calls.push(['set', data])
        },
        update: (data: { time: number }) => {
          if (data.time < last) throw new Error('Cannot update oldest data') // like the real one
          last = data.time
          if (type !== 'volume') drawn.calls.push(['update', data])
        },
        applyOptions: (options: { visible: boolean }) => { if (type === 'volume') drawn.volume = options.visible },
        attachPrimitive: () => undefined,
        priceToCoordinate: (price: number) => 500 - price,
        coordinateToPrice: (y: number) => 500 - y,
        priceScale: () => ({ applyOptions: () => undefined }),
      }
    }
    drawn.crosshair = options.crosshair?.mode
    return {
      addSeries,
      addCustomSeries: () => addSeries('custom'),
      applyOptions: () => undefined,
      timeScale: () => ({
        logicalToCoordinate: (i: number) => i * 10, width: () => 500, applyOptions: () => undefined, subscribeVisibleLogicalRangeChange: () => undefined,
        getVisibleLogicalRange: () => ({ from: 3, to: 9 }), setVisibleLogicalRange: (range: unknown) => { drawn.range = range },
      }),
      paneSize: () => ({ height: 400 }),
      remove: () => drawn.removed++,
    }
  },
}))
// The page loads it later. On a busy computer, the first time can take longer than a test waits.
beforeAll(() => import('./ChartArea'))
beforeEach(() => {
  drawn.calls = []
  drawn.removed = 0
  drawn.broken = false
  drawn.volume = true
  drawn.series = []
  drawn.range = null
})

const market = (symbol: string) => ({
  symbol, price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maintenance_rate: '0.005000', maker_fee: '0.000200', taker_fee: '0.000500', index_price: '60000.0', mark_price: '60000.0', last_price: null, funding_rate: '0.000100', next_funding_at: null,
})
const candle = (minute: number, close: string, volume: string) => ({
  time: `2026-01-02T12:0${String(minute)}:00Z`, open: '60000.0', high: '70000.0', low: '50000.0', close, volume,
})
const bar = (minute: number, close: number) => ({ time: Date.UTC(2026, 0, 2, 12, minute) / 1000, open: 60000, high: 70000, low: 50000, close })
const history = (symbol: string, interval: string) => `GET /api/v1/markets/${symbol}/candles?interval=${interval}`

const api = {
  'GET /api/v1/me': [401, { error: { code: 'not_logged_in', message: '' } }] as [number, unknown],
  'GET /api/v1/markets': [200, [market('BTC'), market('ETH')]] as [number, unknown],
  'GET /api/v1/markets/BTC/book': [200, { bids: [], asks: [] }] as [number, unknown],
  'GET /api/v1/markets/ETH/book': [200, { bids: [], asks: [] }] as [number, unknown],
  'GET /api/v1/markets/BTC/trades': [200, []] as [number, unknown],
  'GET /api/v1/markets/ETH/trades': [200, []] as [number, unknown],
  [history('BTC', '1m')]: [200, [candle(0, '1', '1'), candle(1, '2', '1')]] as [number, unknown],
  [history('BTC', '5m')]: [200, [candle(5, '500', '1')]] as [number, unknown],
  [history('ETH', '5m')]: [200, []] as [number, unknown], // The timeframe stays the same in another market.
}

function receive(channel: string, data: unknown) {
  act(() => {
    FakeSocket.last().receive({ type: 'data', channel, data })
  })
}

test('history comes first, and then only changes are drawn', async () => {
  fakeApi(api)
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.calls).toContainEqual(['set', [bar(0, 1), bar(1, 2)]]) })
  drawn.calls = []

  receive('candles:BTC:1m', candle(1, '3', '2'))
  await waitFor(() => { expect(drawn.calls).toEqual([['update', bar(1, 3)]]) })
  receive('candles:BTC:1m', candle(2, '4', '1'))
  await waitFor(() => { expect(drawn.calls).toEqual([['update', bar(1, 3)], ['update', bar(2, 4)]]) })
  expect(screen.getByRole('img', { name: /BTC, 1m candles. The last price is 4.0/ })).toBeInTheDocument()
})

test('another interval or market never shows the old candles', async () => {
  fakeApi(api)
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.calls).toContainEqual(['set', [bar(0, 1), bar(1, 2)]]) })

  drawn.calls = []
  await userEvent.click(screen.getByRole('button', { name: '5m' }))
  await waitFor(() => { expect(drawn.calls.at(-1)).toEqual(['set', [bar(5, 500)]]) })
  expect(drawn.removed).toBe(1)
  expect(JSON.stringify(drawn.calls)).not.toContain(JSON.stringify(bar(1, 2)))
  receive('candles:BTC:1m', candle(2, '4', '1')) // A late message of the old interval.
  expect(JSON.stringify(drawn.calls)).not.toContain(JSON.stringify(bar(2, 4)))

  drawn.calls = []
  await userEvent.click(screen.getByRole('link', { name: 'ETH' }))
  expect(await screen.findByText('The chart starts with the first trade.')).toBeInTheDocument()
  expect(drawn.calls.every(([, data]) => Array.isArray(data) && data.length === 0)).toBe(true)
})

test('a custom interval follows the live candles it is made of', async () => {
  localStorage.setItem('timeframe', '2m')
  fakeApi({ ...api, [history('BTC', '2m')]: [200, [{ ...candle(0, '2', '2'), time: '2026-01-02T12:00:00Z' }]] })
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.calls.at(-1)).toEqual(['set', [bar(0, 2)]]) })
  drawn.calls = []
  receive('candles:BTC:1m', candle(2, '4', '1'))
  await waitFor(() => { expect(drawn.calls).toEqual([['update', bar(2, 4)]]) })
  receive('candles:BTC:1m', candle(3, '5', '1'))
  await waitFor(() => { expect(drawn.calls).toEqual([['update', bar(2, 4)], ['update', bar(2, 5)]]) })
})

test('a live candle can arrive before the history', async () => {
  let answer: (() => void) | undefined
  fakeApi(api)
  const fetchNow = globalThis.fetch
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    if (url.includes('interval=1m')) await new Promise<void>((resolve) => { answer = resolve })
    return fetchNow(url, init)
  })
  renderAt('/trade/BTC')
  await waitFor(() => { expect(answer).toBeDefined() })
  receive('candles:BTC:1m', candle(1, '3', '2'))
  await waitFor(() => { expect(drawn.calls.at(-1)?.[1]).toEqual([bar(1, 3)]) })
  answer?.()
  await waitFor(() => { expect(drawn.calls.at(-1)).toEqual(['set', [bar(0, 1), bar(1, 3)]]) })
})

test('a drawing belongs to its market, stays in another interval, and is remembered', async () => {
  const saved = () => JSON.parse(localStorage.getItem('drawings:BTC') ?? '[]') as { points: unknown }[]
  fakeApi(api)
  renderAt('/trade/BTC')
  const chart = await screen.findByRole('img', { name: /The last price is 2.0/ })
  await userEvent.click(screen.getByRole('button', { name: 'Trendline' }))
  for (const [type, x, y] of [['pointerdown', 0, 300], ['pointermove', 10, 200], ['pointerup', 10, 200]] as const) {
    fireEvent(chart, new PointerEvent(type, { clientX: x, clientY: y, bubbles: true, isPrimary: true }))
  }
  expect(saved().map((d) => d.points)).toEqual([[{ time: bar(0, 0).time, price: 200 }, { time: bar(1, 0).time, price: 300 }]])
  expect(screen.getByRole('button', { name: 'Trendline' })).toHaveAttribute('aria-pressed', 'false')
  await userEvent.click(screen.getByRole('button', { name: 'Lock Trendline' }))
  expect(saved()).toEqual([expect.objectContaining({ locked: true })])
  await userEvent.click(screen.getByRole('button', { name: 'Unlock Trendline' }))
  await userEvent.click(screen.getByRole('button', { name: 'Lock all drawings' }))
  expect(screen.queryByRole('toolbar', { name: 'Trendline' })).not.toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: '5m' }))
  await waitFor(() => { expect(drawn.calls.at(-1)).toEqual(['set', [bar(5, 500)]]) })
  expect(screen.getByRole('button', { name: /^Delete all drawings/ })).toBeEnabled()
  await userEvent.click(screen.getByRole('link', { name: 'ETH' }))
  await screen.findByText('The chart starts with the first trade.')
  expect(screen.getByRole('button', { name: /^Delete all drawings/ })).toBeDisabled()
  expect(saved()).toHaveLength(1)
})

test('the crosshair follows the pointer, and does not jump to the prices of a candle', async () => {
  fakeApi(api)
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.crosshair).toBe(0) })
})

test('indicators can be hidden', async () => {
  localStorage.setItem('indicatorsHidden', 'yes')
  fakeApi(api)
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.volume).toBe(false) })
})

test('another chart type draws the same candles in its own way, and keeps the place', async () => {
  fakeApi(api)
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.calls).toContainEqual(['set', [bar(0, 1), bar(1, 2)]]) })
  const choose = async (from: string, to: string) => {
    drawn.calls = []
    await userEvent.click(screen.getByRole('button', { name: `Chart type: ${from}` }))
    await userEvent.click(within(screen.getByRole('dialog', { name: 'Chart type' })).getByRole('button', { name: to }))
  }
  const [t0, t1] = [bar(0, 0).time, bar(1, 0).time]

  await choose('Candles', 'Line')
  await waitFor(() => { expect(drawn.calls).toEqual([['set', [{ time: t0, value: 1 }, { time: t1, value: 2 }]]]) })
  expect(drawn.range).toEqual({ from: 3, to: 9 })
  expect(screen.getByRole('img', { name: /BTC, 1m candles as Line. The last price is 2.0/ })).toBeInTheDocument()
  receive('candles:BTC:1m', candle(1, '3', '2'))
  await waitFor(() => { expect(drawn.calls.at(-1)).toEqual(['update', { time: t1, value: 3 }]) })

  // Hollow means that the price rose within the candle. The color compares it with the candle before.
  await choose('Line', 'Hollow candles')
  await waitFor(() => { expect(drawn.calls.at(-1)?.[1]).toEqual([
    { ...bar(0, 1), color: '#f6637a', borderColor: '#f6637a', wickColor: '#f6637a' },
    { ...bar(1, 3), color: '#2ebd85', borderColor: '#2ebd85', wickColor: '#2ebd85' },
  ]) })
  // Renko has other places, so the old one means nothing there.
  drawn.range = null
  await choose('Hollow candles', 'Renko')
  await waitFor(() => { expect(drawn.calls).not.toEqual([]) })
  expect(drawn.range).toBeNull()
  for (const [from, to] of [['Renko', 'Bars'], ['Bars', 'Area'], ['Area', 'Baseline'], ['Baseline', 'Kagi'], ['Kagi', 'Point & figure']] as const) await choose(from, to)
  expect(drawn.series).toEqual(['candles', 'line', 'candles', 'candles', 'bars', 'area', 'baseline', 'custom', 'custom'])
  expect(localStorage.getItem('chartType')).toBe('pointFigure')
})

test('a broken chart does not take the rest of the page with it', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
  drawn.broken = true
  fakeApi(api)
  renderAt('/trade/BTC')
  expect(await screen.findByText("The chart can't be shown.")).toBeInTheDocument()
  expect(screen.getByRole('region', { name: 'Order book' })).toBeInTheDocument()
})
