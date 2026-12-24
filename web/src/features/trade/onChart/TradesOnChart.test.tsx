import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { SeriesMarker, Time } from 'lightweight-charts'
import { beforeEach, expect, test, vi } from 'vitest'
import { apiError, fakeApi } from '../../../test/render'
import type { Market } from '../api'
import type { PriceBar } from '../priceBars'
import type { Shown } from './trades'
import { TradesOnChart, type Surface } from './TradesOnChart'

const drawn = vi.hoisted(() => ({ marks: [] as unknown[], options: undefined as unknown }))
vi.mock('lightweight-charts', () => ({
  LineStyle: { Solid: 0, Dashed: 2 },
  createSeriesMarkers: (_: unknown, __: unknown, options: unknown) => ((drawn.options = options), { setMarkers: (marks: unknown[]) => { drawn.marks = marks }, detach: () => { drawn.marks = [] } }),
}))

const market: Market = {
  symbol: 'BTCUSDT-PERP', price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maintenance_rate: '0.005000', maker_fee: '0.000200', taker_fee: '0.000500', index_price: '300.0', mark_price: '300.0', last_price: null, funding_rate: '0', next_funding_at: null,
}
const position = {
  symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', entry_price: '290.0', mark_price: '300.0', margin: '2.900000', unrealized_pnl: '1.000000',
  liquidation_price: '262.3', leverage: 10, take_profit: '320.0', stop_loss: '280.0', closing: false,
}
const order = {
  id: 'o1', symbol: 'BTCUSDT-PERP', side: 'buy', type: 'limit', price: '285.0', quantity: '0.100', filled: '0.040', status: 'partially_filled', reason: '',
  reduce_only: false, take_profit: null, stop_loss: null, version: 1, created_at: '2026-01-02T12:00:00Z',
}
const account = (...positions: unknown[]) => ({ available: '1000.000000', in_orders: '0.000000', in_positions: '2.900000', positions, leverage: {} })
const PLACE = 'POST /api/v1/orders'
type Reply = [number, unknown]
const api = {
  'GET /api/v1/account': [200, account(position)] as Reply,
  'GET /api/v1/orders?state=open&symbol=BTCUSDT-PERP': [200, { items: [order], next: null }] as Reply,
  'GET /api/v1/markets/BTCUSDT-PERP/book': [200, { bids: [['299.0', '1.000']], asks: [] }] as Reply,
  'GET /api/v1/fills?symbol=BTCUSDT-PERP': [200, {
    items: [{ id: 'f1', order_id: 'x', symbol: 'BTCUSDT-PERP', side: 'buy', price: '290.0', quantity: '0.100', fee: '0', realized_pnl: '0', role: 'taker', created_at: '2026-01-02T12:01:30Z' }],
    next: null,
  }] as Reply,
}
const bars: PriceBar[] = [0, 1].map((m) => ({ time: Date.UTC(2026, 0, 2, 12, m) / 1000, open: 1, high: 1, low: 1, close: 1, volume: 1 }))
const all: Shown = { orders: true, positions: true, history: true, liquidation: true }

let prices: number[] = []
let paint = () => { /* set when the component attaches to the chart */ }
/** One pixel is one dollar, and the chart shows 200 to 400. */
let top = 400
function surface(): Surface {
  return {
    removed: false,
    chart: { paneSize: () => ({ height: 200, width: 600 }) },
    series: {
      priceToCoordinate: (price: number) => top - price,
      createPriceLine: ({ price }: { price: number }) => { prices.push(price); return { price } },
      removePriceLine: ({ price }: { price: number }) => { prices.splice(prices.indexOf(price), 1) },
      attachPrimitive: (p: { paneViews: () => { renderer: () => { draw: () => void } }[] }) => { paint = () => { p.paneViews()[0]?.renderer().draw() } },
      detachPrimitive: () => undefined,
    },
  } as unknown as Surface
}

function show(shown: Partial<Shown> = {}, onPlaced = vi.fn(), at = 1) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const chart = surface()
  const ui = (now: Shown) => (
    <QueryClientProvider client={client}>
      <TradesOnChart surface={chart} market={market} bars={bars} at={at} shown={now} corner={{ current: null }} passive={false} onPlaced={onPlaced} />
    </QueryClientProvider>
  )
  const { rerender } = render(ui({ ...all, ...shown }))
  return { client, onPlaced, change: (next: Partial<Shown>) => { rerender(ui({ ...all, ...next })) } }
}
const labels = async () => within(await screen.findByRole('list', { name: 'Your trades on the chart' }))

test('the arrows never change the scale of the prices', async () => {
  fakeApi(api)
  show()
  await waitFor(() => { expect(drawn.marks).toHaveLength(1) })
  expect(drawn.options).toEqual({ autoScale: false })
})
const row = async (text: string | RegExp) => {
  const item = (await (await labels()).findByText(text)).closest('li')
  if (!item) throw new Error('not in a list')
  return item
}

beforeEach(() => {
  prices = []
  drawn.marks = []
  top = 400
})

test('the position is on the chart with its profit and size', async () => {
  fakeApi(api)
  show()
  const item = await row('Long 0.100')
  expect(item).toHaveTextContent('+1.00 USDT')
  await waitFor(() => { expect([...prices].sort()).toEqual([262.3, 280, 285, 290, 320]) })
})

test('orders show what is still open, and triggers what they would bring', async () => {
  fakeApi(api)
  show()
  expect(await row('Limit buy')).toHaveTextContent('0.060')
  expect(await row('Take-profit')).toHaveTextContent('+3.00 USDT')
  expect(await row('Stop-loss')).toHaveTextContent('-1.00 USDT')
  expect(await row('Liquidation')).toBeInTheDocument()
})

test('what is unchecked disappears', async () => {
  fakeApi(api)
  const { change } = show()
  await row('Long 0.100')
  await waitFor(() => { expect(drawn.marks).toHaveLength(1) })
  change({ positions: false, history: false })
  expect((await labels()).queryByText('Long 0.100')).not.toBeInTheDocument()
  expect(prices).not.toContain(290)
  expect(drawn.marks).toEqual([])
  expect(await row('Limit buy')).toBeInTheDocument()
})

test('the button closes the position with one click', async () => {
  const calls = fakeApi({ ...api, [PLACE]: [202, { id: 'c1' }] })
  const { onPlaced } = show()
  await userEvent.click(within(await row('Long 0.100')).getByRole('button', { name: 'Close position' }))
  await waitFor(() => { expect(onPlaced).toHaveBeenCalledWith(expect.objectContaining({ id: 'c1' })) })
  expect(calls[0]?.body).toEqual({ symbol: 'BTCUSDT-PERP', side: 'sell', type: 'market', quantity: '0.100', reduce_only: true })
})

test('a position that the exchange is closing has no buttons', async () => {
  fakeApi({ ...api, 'GET /api/v1/account': [200, account({ ...position, closing: true })] })
  show()
  const item = await row('Long 0.100')
  expect(item).toHaveTextContent('Closing…')
  expect(within(item).queryByRole('button')).not.toBeInTheDocument()
})

test('orders and triggers can be cancelled on the chart', async () => {
  const calls = fakeApi({ ...api, 'DELETE /api/v1/orders/o1': [202, {}], 'PUT /api/v1/positions/BTCUSDT-PERP/triggers': [202, {}] })
  show()
  await userEvent.click(within(await row('Limit buy')).getByRole('button', { name: 'Cancel order' }))
  await waitFor(() => { expect(calls[0]?.route).toBe('DELETE /api/v1/orders/o1') })
  await userEvent.click(within(await row('Take-profit')).getByRole('button', { name: 'Remove take-profit' }))
  // The stop-loss stays.
  await waitFor(() => { expect(calls[1]?.body).toEqual({ take_profit: '', stop_loss: '280.0' }) })
})

async function openFlip() {
  await userEvent.click(within(await row('Long 0.100')).getByRole('button', { name: 'Flip position' }))
  return within(await screen.findByRole('dialog', { name: 'Flip your position?' }))
}
const finish = (client: QueryClient, status: string) => {
  act(() => { client.setQueryData(['orders', 'live'], { c1: { ...order, id: 'c1', status, version: 2 } }) })
}

test('a flip asks first, closes, and opens the other side only when that is done', async () => {
  const calls = fakeApi({ ...api, 'GET /api/v1/orders?symbol=BTCUSDT-PERP': [200, { items: [], next: null }], [PLACE]: [[202, { id: 'c1' }], [202, { id: 'c2' }]] })
  const { client, onPlaced } = show()
  const dialog = await openFlip()
  expect(calls).toEqual([])
  await userEvent.click(dialog.getByRole('button', { name: 'Flip to short' }))
  await waitFor(() => { expect(calls).toHaveLength(1) })
  expect(calls[0]?.body).toMatchObject({ side: 'sell', quantity: '0.100', reduce_only: true })
  expect(await row('Long 0.100')).toHaveTextContent('Flipping…')
  await new Promise((done) => setTimeout(done, 150))
  expect(calls).toHaveLength(1)

  finish(client, 'filled')
  await waitFor(() => { expect(calls).toHaveLength(2) })
  expect(calls[1]?.body).toMatchObject({ side: 'sell', quantity: '0.100', reduce_only: false })
  expect(calls[1]?.headers.get('Idempotency-Key')).not.toBe(calls[0]?.headers.get('Idempotency-Key'))
  await waitFor(() => { expect(onPlaced).toHaveBeenLastCalledWith(expect.objectContaining({ id: 'c2' })) })
})

test('if the position could not be closed completely, nothing new is opened', async () => {
  const calls = fakeApi({ ...api, [PLACE]: [202, { id: 'c1' }] })
  const { client } = show()
  await userEvent.click((await openFlip()).getByRole('button', { name: 'Flip to short' }))
  await waitFor(() => { expect(calls).toHaveLength(1) })
  finish(client, 'cancelled')
  await waitFor(async () => { expect(await row('Long 0.100')).not.toHaveTextContent('Flipping…') })
  expect(calls).toHaveLength(1)
})

test('a half-finished flip says that the position is closed', async () => {
  fakeApi({ ...api, [PLACE]: [[202, { id: 'c1' }], [503, apiError('unavailable', 'Try again later.')]] })
  const { client } = show()
  await userEvent.click((await openFlip()).getByRole('button', { name: 'Flip to short' }))
  await screen.findByText('Flipping…')
  finish(client, 'filled')
  expect(await screen.findByRole('alert')).toHaveTextContent("Your position is closed, but the new one wasn't opened. Try again later.")
})

test('a flip that is too large for the money says so before it starts', async () => {
  fakeApi({ ...api, 'GET /api/v1/account': [200, { ...account({ ...position, unrealized_pnl: '-1.500000' }), available: '0.000000' }] })
  show()
  expect((await openFlip()).getByText(/Your money is enough for 0\.0\d\d BTC/)).toBeInTheDocument()
})

test('labels follow their prices, and only the position and its liquidation stay at the edge', async () => {
  fakeApi(api)
  show()
  const [long, limit] = [await row('Long 0.100'), await row('Limit buy')]
  await row('Liquidation')
  act(() => { paint() })
  expect(long.style.transform).toBe('translateY(110px)')
  expect(long.dataset.off).toBeUndefined()
  top = 250 // Now the chart shows 50 to 250.
  act(() => { paint() })
  expect(long.dataset.off).toBe('up')
  expect(long).toBeVisible()
  expect(limit).not.toBeVisible()
})

test('old trades are marks, and the pointer tells more', async () => {
  fakeApi(api)
  show()
  await waitFor(() => { expect(drawn.marks).toHaveLength(1) })
  expect(drawn.marks[0] as SeriesMarker<Time>).toMatchObject({ time: bars[1]?.time, position: 'belowBar', shape: 'arrowUp', text: 'B' })
  expect(await screen.findByText('Bought 0.100 at 290.0')).toBeInTheDocument()
})

test('an error can be closed, and the next one appears again', async () => {
  fakeApi({ ...api, 'DELETE /api/v1/orders/o1': [503, apiError('unavailable', 'Try again later.')] })
  show()
  const cancel = async () => { await userEvent.click(within(await row('Limit buy')).getByRole('button', { name: 'Cancel order' })) }
  await cancel()
  expect(await screen.findByRole('alert')).toHaveTextContent('Try again later.')
  await userEvent.click(screen.getByRole('button', { name: 'Close this message' }))
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  await cancel()
  expect(await screen.findByRole('alert')).toBeInTheDocument()
})
