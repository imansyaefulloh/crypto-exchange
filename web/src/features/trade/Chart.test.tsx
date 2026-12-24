import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, beforeEach, expect, test, vi } from 'vitest'
import { fakeApi, renderAt } from '../../test/render'
import { FakeSocket } from '../../test/socket'

// jsdom has no canvas, so we only look at what the chart is told to draw.
const drawn = vi.hoisted(() => ({ calls: [] as [kind: string, data: unknown][], removed: 0, prices: [] as number[], broken: false, volume: true, crosshair: undefined as unknown, series: [] as string[], range: null as unknown, options: null as unknown, base: [] as unknown[], visible: { from: 3, to: 9 }, fontSizes: [] as unknown[], move: (): void => undefined, hover: ((): void => undefined) as (at: { logical?: number }) => void, lines: [] as { type: string; pane: number; data: { time: number; value?: number }[] }[] }))
vi.mock('lightweight-charts', () => ({
  CandlestickSeries: 'candles',
  HistogramSeries: 'volume',
  BarSeries: 'bars',
  LineSeries: 'line',
  LineStyle: { Solid: 0, Dashed: 2 },
  createSeriesMarkers: () => ({ setMarkers: () => undefined, detach: () => undefined }),
  AreaSeries: 'area',
  BaselineSeries: 'baseline',
  customSeriesDefaultOptions: {},
  TickMarkType: { Time: 3 },
  CrosshairMode: { Normal: 0, Magnet: 1 },
  createChart: (_: unknown, options: { crosshair?: { mode?: number } }) => {
    // Only indicators say where they want to be.
    const addSeries = (type: string, _?: unknown, pane?: number) => {
      if (pane !== undefined) {
        const line = { type, pane, data: [] as { time: number; value?: number }[] }
        drawn.lines.push(line)
        return {
          line,
          setData: (data: typeof line.data) => { line.data = [...data] },
          update: (row: { time: number }) => { line.data = [...line.data.filter((d) => d.time !== row.time), row] },
          createPriceLine: () => undefined,
        }
      }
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
        applyOptions: (options: { visible: boolean; baseValue?: { price: number } }) => {
          if (type === 'volume') drawn.volume = options.visible
          if (options.baseValue) drawn.base.push(options.baseValue.price)
        },
        attachPrimitive: () => undefined,
        detachPrimitive: () => undefined,
        createPriceLine: ({ price }: { price: number }) => { drawn.prices.push(price); return { price } },
        removePriceLine: ({ price }: { price: number }) => { drawn.prices.splice(drawn.prices.indexOf(price), 1) },
        priceToCoordinate: (price: number) => 500 - price,
        coordinateToPrice: (y: number) => 500 - y,
        priceScale: () => ({ applyOptions: () => undefined, options: () => ({ autoScale: true }) }),
      }
    }
    drawn.crosshair = options.crosshair?.mode
    drawn.options = options
    return {
      addSeries,
      addCustomSeries: () => addSeries('custom'),
      removeSeries: ({ line }: { line: unknown }) => { drawn.lines = drawn.lines.filter((l) => l !== line) },
      panes: () => [],
      subscribeCrosshairMove: (f: typeof drawn.hover) => { drawn.hover = f },
      applyOptions: (o: { layout?: { fontSize: number } }) => { if (o.layout) drawn.fontSizes.push(o.layout.fontSize) },
      timeScale: () => ({
        logicalToCoordinate: (i: number) => i * 10, width: () => 500, applyOptions: () => undefined, subscribeVisibleLogicalRangeChange: (f: () => void) => { drawn.move = f },
        getVisibleLogicalRange: () => drawn.visible, setVisibleLogicalRange: (range: unknown) => { drawn.range = range },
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
  drawn.prices = []
  drawn.broken = false
  drawn.volume = true
  drawn.series = []
  drawn.range = null
  drawn.base = []
  drawn.lines = []
  drawn.visible = { from: 3, to: 9 }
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
  await choose('Renko', 'Bars')
  await waitFor(() => { expect(drawn.calls).not.toEqual([]) })
  expect(drawn.range).toBeNull()
  for (const [from, to] of [['Bars', 'Area'], ['Area', 'Baseline'], ['Baseline', 'Kagi'], ['Kagi', 'Point & figure']] as const) await choose(from, to)
  expect(drawn.series).toEqual(['candles', 'line', 'candles', 'candles', 'bars', 'area', 'baseline', 'custom', 'custom'])
  expect(localStorage.getItem('chartType')).toBe('pointFigure')
})

test('the baseline stays in the middle of what is in sight', async () => {
  localStorage.setItem('chartType', 'baseline')
  drawn.visible = { from: 0, to: 5 }
  fakeApi(api)
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.base.at(-1)).toBe(1.5) })
  drawn.visible = { from: 1, to: 5 }
  drawn.move()
  expect(drawn.base.at(-1)).toBe(2)
})

test('the time axis shows a clock, but only dates when a candle is a day or longer', async () => {
  localStorage.setItem('timeframe', '1d')
  fakeApi({ ...api, [history('BTC', '1d')]: [200, [candle(0, '1', '1')]] })
  type Options = { layout: { panes: { separatorColor: string } }; timeScale: { timeVisible: boolean; tickMarkFormatter: (time: number, type: number) => string }; localization: { timeFormatter: (time: number) => string } }
  const format = () => {
    const { timeScale, localization } = drawn.options as Options
    const midnight = Date.UTC(2026, 0, 2) / 1000
    return [timeScale.timeVisible, timeScale.tickMarkFormatter(midnight, 2), timeScale.tickMarkFormatter(midnight, 3), localization.timeFormatter(midnight)]
  }
  const at = (options: Intl.DateTimeFormatOptions) => new Date(Date.UTC(2026, 0, 2)).toLocaleString(undefined, options)
  const day = { day: 'numeric', month: 'short' } as const
  const clock = { hour: '2-digit', minute: '2-digit' } as const
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.calls.at(-1)?.[1]).toHaveLength(1) })
  expect((drawn.options as Options).layout.panes.separatorColor).toBe('#2b3139') // By default, it's white.
  // A day begins at midnight in UTC, whatever the time is here.
  const utc = at({ ...day, timeZone: 'UTC' })
  const [visible, date, , pointer] = format()
  expect([visible, date, pointer]).toEqual([false, utc, utc])
  await userEvent.click(screen.getByRole('button', { name: '1m' }))
  await waitFor(() => { expect(format()).toEqual([true, at(day), at(clock), at({ ...day, ...clock })]) })
})

test('the text of the chart grows with the page', async () => {
  fakeApi(api)
  renderAt('/trade/BTC')
  await screen.findByRole('img', { name: /The last price is 2.0/ })
  document.documentElement.style.fontSize = '20px'
  fireEvent(window, new Event('resize'))
  document.documentElement.style.fontSize = ''
  expect(drawn.fontSizes.at(-1)).toBe(15)
})

test('a chart that cannot load says why', async () => {
  fakeApi({ ...api, [history('BTC', '1m')]: [400, { error: { code: 'bad_request', message: 'No candles today.' } }] })
  renderAt('/trade/BTC')
  expect(await screen.findByText(/No candles today/)).toBeInTheDocument()
})

test('drawings can be deleted, and choosing a tool shows hidden ones', async () => {
  const points = [{ time: bar(0, 0).time, price: 200 }, { time: bar(1, 0).time, price: 300 }]
  localStorage.setItem('drawings:BTC', JSON.stringify(['a', 'b', 'c'].map((id) => ({ id, kind: 'trendline', points }))))
  localStorage.setItem('drawingsHidden', 'yes')
  localStorage.setItem('magnet', 'weak')
  fakeApi(api)
  renderAt('/trade/BTC')
  const chart = await screen.findByRole('img', { name: /The last price is 2.0/ })
  expect(screen.getByRole('button', { name: 'Magnet' })).toHaveAttribute('aria-pressed', 'true')
  await userEvent.click(screen.getByRole('button', { name: 'Trendline' }))
  expect(localStorage.getItem('drawingsHidden')).toBe('no')
  await userEvent.click(screen.getByRole('button', { name: 'Pointer' }))

  for (const type of ['pointerdown', 'pointerup']) fireEvent(chart, new PointerEvent(type, { clientX: 5, clientY: 250, bubbles: true, isPrimary: true }))
  await userEvent.click(screen.getByRole('button', { name: 'Delete Trendline' }))
  expect(JSON.parse(localStorage.getItem('drawings:BTC') ?? '')).toHaveLength(2)
  await userEvent.click(screen.getByRole('button', { name: 'Delete all drawings (2)' }))
  await userEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete' }))
  expect(localStorage.getItem('drawings:BTC')).toBe('[]')
})

test('a broken chart does not take the rest of the page with it', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
  drawn.broken = true
  fakeApi(api)
  renderAt('/trade/BTC')
  expect(await screen.findByText("The chart can't be shown.")).toBeInTheDocument()
  expect(screen.getByRole('region', { name: 'Order book' })).toBeInTheDocument()
})

const ma = { id: 'a', kind: 'ma', inputs: { length: 2, source: 'close' }, colors: ['#f0b90b'] }
const cvd = { id: 'b', kind: 'cvd', inputs: { reset: 'never' }, colors: ['#5ac8fa'] }
const legend = async () => within(await screen.findByRole('list', { name: 'Indicators on the chart' }))

test('indicators follow the candles, and their values are on the chart', async () => {
  localStorage.setItem('indicators', JSON.stringify([ma, cvd]))
  fakeApi({ ...api, [history('BTC', '1m')]: [200, [{ ...candle(0, '1', '2'), buy_volume: '2' }, { ...candle(1, '2', '1'), buy_volume: '0.25' }]] })
  renderAt('/trade/BTC')
  const list = await legend()
  await waitFor(() => { expect(drawn.lines.map((l) => [l.pane, ...l.data.map((d) => d.value)])).toEqual([[0, undefined, 1.5], [1, 2, 1.5]]) })
  expect(list.getAllByRole('listitem').map((row) => row.textContent)).toEqual(['MA 2 close 1.5', 'CVD 1.500'])

  receive('candles:BTC:1m', { ...candle(1, '4', '2'), buy_volume: '0.25' })
  await waitFor(() => { expect(drawn.lines.map((l) => l.data.at(-1)?.value)).toEqual([2.5, 0.5]) })
  expect(list.getByText('2.5')).toBeInTheDocument()
})

test('the values are those of the candle under the pointer', async () => {
  localStorage.setItem('indicators', JSON.stringify([{ ...ma, inputs: { length: 1, source: 'close' } }]))
  fakeApi(api)
  renderAt('/trade/BTC')
  const list = await legend()
  await waitFor(() => { expect(list.getByRole('listitem')).toHaveTextContent('MA 1 close 2.0') })
  act(() => { drawn.hover({ logical: 0 }) })
  expect(list.getByRole('listitem')).toHaveTextContent('MA 1 close 1.0')
  expect(screen.getByText('C', { exact: false, selector: 'p > span' })).toHaveTextContent('C 1.0')
  act(() => { drawn.hover({ logical: 7 }) }) // To the right of the newest candle.
  expect(list.getByRole('listitem')).toHaveTextContent('MA 1 close 2.0')
  act(() => { drawn.hover({ logical: 0 }) })
  act(() => { drawn.hover({}) })
  expect(list.getByRole('listitem')).toHaveTextContent('MA 1 close 2.0')
})

test('an indicator says when it needs more candles', async () => {
  localStorage.setItem('indicators', JSON.stringify([{ ...ma, inputs: { length: 99, source: 'close' } }]))
  fakeApi(api)
  renderAt('/trade/BTC')
  await waitFor(async () => { expect((await legend()).getByRole('listitem')).toHaveTextContent('MA 99 close needs more candles') })
})

test('indicators can be added, changed, hidden, and removed on the chart', async () => {
  localStorage.setItem('indicatorsHidden', 'yes')
  fakeApi(api)
  renderAt('/trade/BTC')
  await screen.findByRole('img', { name: /The last price is 2.0/ })
  await userEvent.click(screen.getByRole('button', { name: 'Indicators' }))
  await userEvent.click(screen.getByRole('button', { name: 'Add MACD' }))
  await userEvent.click(within(screen.getByRole('dialog', { name: 'Indicators' })).getByRole('button', { name: 'Close' }))
  // Nobody wants to add something and not see it.
  expect(localStorage.getItem('indicatorsHidden')).toBe('no')
  await waitFor(() => { expect(drawn.lines.map((l) => [l.type, l.pane])).toEqual([['volume', 1], ['line', 1], ['line', 1]]) })
  const list = await legend()

  await userEvent.click(list.getByRole('button', { name: /^Settings of MACD/ }))
  const fast = screen.getByLabelText('Fast length')
  await userEvent.clear(fast)
  await userEvent.type(fast, '3')
  await userEvent.click(screen.getByRole('button', { name: 'Save' }))
  expect(list.getByText('MACD 3 26 9 close')).toBeInTheDocument()

  // A hidden one keeps its row, so that it can come back.
  await userEvent.click(list.getByRole('button', { name: /^Hide MACD/ }))
  expect(drawn.lines).toEqual([])
  await userEvent.click(list.getByRole('button', { name: /^Show MACD/ }))
  expect(drawn.lines).toHaveLength(3)
  await userEvent.click(list.getByRole('button', { name: /^Remove MACD/ }))
  expect(drawn.lines).toEqual([])
  expect(localStorage.getItem('indicators')).toBe('[]')
})

const loggedIn = {
  ...api,
  'GET /api/v1/me': [200, { id: '1', email: 'ana@example.com', verified: true }] as [number, unknown],
  'GET /api/v1/account': [200, {
    available: '1000.000000', in_orders: '0.000000', in_positions: '10.000000', leverage: {},
    positions: [{
      symbol: 'BTC', side: 'short', quantity: '0.100', entry_price: '300.0', mark_price: '290.0', margin: '3.000000', unrealized_pnl: '1.000000',
      liquidation_price: '330.0', leverage: 10, take_profit: null, stop_loss: null, closing: false,
    }],
  }] as [number, unknown],
  'GET /api/v1/orders?state=open&symbol=BTC': [200, { items: [], next: null }] as [number, unknown],
  'GET /api/v1/fills?symbol=BTC': [200, { items: [], next: null }] as [number, unknown],
}

test('checkboxes choose which trades are on the chart, and the browser remembers it', async () => {
  fakeApi(loggedIn)
  const { unmount } = renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.prices).toEqual([300, 330]) })

  await userEvent.click(screen.getByRole('button', { name: 'Trades on the chart' }))
  const menu = within(screen.getByRole('dialog', { name: 'Trades on the chart' }))
  expect(menu.getAllByRole('checkbox').map((c) => c.closest('label')?.textContent)).toEqual(['Open orders', 'Positions', 'Order history', 'Liquidation price'])
  await userEvent.click(menu.getByRole('checkbox', { name: 'Liquidation price' }))
  expect(drawn.prices).toEqual([300])
  await userEvent.keyboard('{Escape}')
  expect(screen.queryByRole('dialog', { name: 'Trades on the chart' })).not.toBeInTheDocument()

  // Another interval is a new chart, which needs the same lines.
  await userEvent.click(screen.getByRole('button', { name: '5m' }))
  await waitFor(() => { expect(drawn.removed).toBe(1) })
  await waitFor(() => { expect(drawn.prices.at(-1)).toBe(300) })

  unmount()
  drawn.prices = []
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.prices).toEqual([300]) })
})

test('a visitor has no trades to choose', async () => {
  fakeApi(api)
  renderAt('/trade/BTC')
  await waitFor(() => { expect(drawn.calls).not.toEqual([]) })
  expect(screen.queryByRole('button', { name: 'Trades on the chart' })).not.toBeInTheDocument()
})

test('the browser remembers the choices of the price scale', async () => {
  fakeApi(api)
  const { unmount } = renderAt('/trade/BTC')
  const open = async () => { await userEvent.click(await screen.findByRole('button', { name: 'Price scale' })) }
  await open()
  await userEvent.click(screen.getByRole('menuitemcheckbox', { name: 'Invert scale' }))
  unmount()
  renderAt('/trade/BTC')
  await open()
  expect(screen.getByRole('menuitemcheckbox', { name: 'Invert scale' })).toBeChecked()
})
