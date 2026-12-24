import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'
import { fakeApi, renderAt } from '../../test/render'
import { FakeSocket } from '../../test/socket'

const market = {
  symbol: 'BTCUSDT-PERP', price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maintenance_rate: '0.005000',  maker_fee: '0.000200', taker_fee: '0.000500', index_price: '60000.0', mark_price: '60000.0', last_price: null, funding_rate: '0.000100', next_funding_at: null,
}
const order = {
  id: 'o1', symbol: 'BTCUSDT-PERP', side: 'buy', type: 'limit', price: '59000.0', quantity: '0.100', filled: '0.000',
  status: 'open', reason: '', version: 1, created_at: '2026-01-02T03:04:05Z',
}
const page = (...items: unknown[]) => ({ items, next: null })
const OPEN = 'GET /api/v1/orders?state=open&symbol=BTCUSDT-PERP'
const RECENT = 'GET /api/v1/orders?symbol=BTCUSDT-PERP'
const PLACE = 'POST /api/v1/orders'
// A real chart needs a canvas. Chart.test.tsx covers it.
vi.mock('./Chart', () => ({ default: () => null }))

const base = {
  'GET /api/v1/markets/BTCUSDT-PERP/trades': [200, []] as [number, unknown],
  'GET /api/v1/me': [200, { id: '1', email: 'ana@example.com', verified: true }] as [number, unknown],
  'GET /api/v1/account': [200, { available: '1000.000000', in_orders: '0.000000', in_positions: '0.000000', positions: [], leverage: {} }] as [number, unknown],
  'GET /api/v1/markets': [200, [market, { ...market, symbol: 'ETHUSDT-PERP' }]] as [number, unknown],
  'GET /api/v1/markets/BTCUSDT-PERP/book': [200, { bids: [['59500.0', '1.500']], asks: [['60100.0', '0.200']] }] as [number, unknown],
  [OPEN]: [200, page()] as [number, unknown],
}

const side = async (name: 'Buy' | 'Sell') => within(await screen.findByRole('group', { name: `${name} order` }))

async function fill(name: 'Buy' | 'Sell', price: string, quantity: string) {
  const form = await side(name)
  await userEvent.clear(form.getByLabelText('Price in USDT'))
  await userEvent.type(form.getByLabelText('Price in USDT'), price)
  await userEvent.type(form.getByLabelText('Size in BTC'), quantity)
}

test('the form shows the cost before an order is sent', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')

  await fill('Buy', '59000', '0.1')
  const buy = screen.getByLabelText('Cost of Buy / Long')
  // The margin is 590, and the fee at most 2.95.
  expect(buy).toHaveTextContent('Cost592.95 USDT')
  expect(buy).toHaveTextContent('Fees up to2.95 USDT')
  expect(buy).toHaveTextContent('Max0.168 BTC')
  // Each side has its own size.
  expect(screen.getByLabelText('Cost of Sell / Short')).toHaveTextContent('Cost0.00 USDT')

  // A sell could fill at the best buy price, 59,500.
  await fill('Sell', '59000', '0.1')
  expect(screen.getByLabelText('Cost of Sell / Short')).toHaveTextContent('Cost597.98 USDT')
})

test('an order is pending until the engine accepts it, and can be cancelled', async () => {
  const calls = fakeApi({
    ...base,
    [RECENT]: [200, page()],
    [PLACE]: [202, { id: 'o1', status: 'pending' }],
    'DELETE /api/v1/orders/o1': [202, { status: 'pending' }],
  })
  renderAt('/trade/BTCUSDT-PERP')
  await fill('Buy', '59000', '0.1')

  await userEvent.click(screen.getByRole('button', { name: 'Buy / Long' }))

  await userEvent.click(await screen.findByRole('tab', { name: /^Open orders/ }))
  const orders = screen.getByRole('region', { name: 'Open orders' })
  expect(await within(orders).findByText('Pending')).toBeInTheDocument()
  expect(calls[0]?.body).toEqual({ symbol: 'BTCUSDT-PERP', side: 'buy', type: 'limit', price: '59000', quantity: '0.1', reduce_only: false })
  const socket = await connected()
  news(socket, { type: 'order', order })
  expect(await within(orders).findByText('Open')).toBeInTheDocument()
  expect(within(orders).queryByText('Pending')).not.toBeInTheDocument()

  await userEvent.click(within(orders).getByRole('button', { name: 'Cancel' }))
  news(socket, { type: 'order', order: { ...order, version: 2, status: 'cancelled', reason: 'cancelled_by_user' } })
  expect(await within(orders).findByText('You have no open orders.')).toBeInTheDocument()
})

test('a rejected order says what to do next', async () => {
  fakeApi({
    ...base,
    [RECENT]: [200, page({ ...order, status: 'rejected', reason: 'insufficient_margin' })],
    [PLACE]: [202, { id: 'o1', status: 'pending' }],
  })
  renderAt('/trade/BTCUSDT-PERP')
  await fill('Sell', '59000', '5')

  await userEvent.click(screen.getByRole('button', { name: 'Sell / Short' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('Deposit more or choose a smaller quantity.')
})

test('bad numbers are explained and cannot be sent', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  await fill('Buy', '59000.55', '0.1')
  expect(screen.getByRole('alert')).toHaveTextContent('up to 1 decimals')
  expect(screen.getByRole('button', { name: 'Buy / Long' })).toBeDisabled()
})

test('visitors can look at the market, and use a price from the book after logging in', async () => {
  fakeApi({ ...base, 'GET /api/v1/me': [401, {}] })
  renderAt('/trade/BTCUSDT-PERP')
  expect(await screen.findByText('60,100.0')).toBeInTheDocument()
  expect(await screen.findByText(/to trade\./)).toBeInTheDocument()
  expect(screen.queryByRole('region', { name: 'Open orders' })).not.toBeInTheDocument()
})

test('positions show the side, the values, and the liquidation price', async () => {
  const position = {
    symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', entry_price: '60000.0', mark_price: '59000.0', margin: '600.000000',
    unrealized_pnl: '-100.000000', liquidation_price: '54271.3', leverage: 10, take_profit: null, stop_loss: null, closing: false,
  }
  const short = { ...position, symbol: 'ETHUSDT-PERP', side: 'short', unrealized_pnl: '5.000000', liquidation_price: null }
  fakeApi({
    ...base,
    'GET /api/v1/account': [200, { available: '1.000000', in_orders: '0.000000', in_positions: '1200.000000', positions: [position, short], leverage: {} }],
  })
  renderAt('/trade/BTCUSDT-PERP')

  const rows = within(await screen.findByRole('region', { name: 'Positions' }))
  expect((await rows.findByText('Long 10x')).closest('tr')).toHaveTextContent('60,000.059,000.054,271.3600.00 USDT5%-100.00 USDTNoneSetClose')
  expect(rows.getByText('Short 10x').closest('tr')).toHaveTextContent('None600.00 USDT4%+5.00 USDTNoneSetClose')
})

test('a market order shows its worst cost and what happened', async () => {
  const calls = fakeApi({
    ...base,
    'GET /api/v1/account': [200, { available: '1000.000000', in_orders: '0.000000', in_positions: '0.000000', positions: [], leverage: { 'BTCUSDT-PERP': 20 } }],
    [RECENT]: [200, page({ ...order, type: 'market', status: 'cancelled', filled: '0.040', reason: 'no_liquidity' })],
    [PLACE]: [202, { id: 'o1', status: 'pending' }],
  })
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByLabelText('Market'))
  await userEvent.type((await side('Buy')).getByLabelText('Size in BTC'), '0.1')

  // 0.1 BTC at 60,600 with 20x leverage, and a fee of 3.03.
  expect(await screen.findByRole('button', { name: 'Leverage 20x' })).toBeInTheDocument()
  expect(screen.getByLabelText('Cost of Buy / Long')).toHaveTextContent('Cost306.03 USDT')
  expect(screen.queryByLabelText('Price in USDT')).not.toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Buy / Long' }))
  expect(calls[0]?.body).toEqual({ symbol: 'BTCUSDT-PERP', side: 'buy', type: 'market', quantity: '0.1', reduce_only: false })
  expect(await screen.findByRole('alert')).toHaveTextContent('Only 0.04 was filled. Nobody offered a price')
})

test('close sends a reduce-only market order for the whole position', async () => {
  const position = {
    symbol: 'ETHUSDT-PERP', side: 'short', quantity: '0.50', entry_price: '3000.00', mark_price: '3000.00', margin: '150.000000',
    unrealized_pnl: '0.000000', liquidation_price: '3283.58', leverage: 10,
  }
  const calls = fakeApi({
    ...base,
    'GET /api/v1/account': [200, { available: '0.000000', in_orders: '0.000000', in_positions: '150.000000', positions: [position], leverage: {} }],
    'GET /api/v1/orders?symbol=ETHUSDT-PERP': [200, page({ ...order, status: 'filled' })],
    [PLACE]: [202, { id: 'o1', status: 'pending' }],
  })
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByRole('button', { name: 'Close ETHUSDT-PERP' }))
  expect(calls[0]?.body).toEqual({ symbol: 'ETHUSDT-PERP', side: 'buy', type: 'market', quantity: '0.50', reduce_only: true })
  expect(await screen.findByText('Your order was filled.')).toBeInTheDocument()
})

const LEVERAGE = 'PUT /api/v1/markets/BTCUSDT-PERP/leverage'

test('leverage is chosen with a slider in a popup, and a refusal says what to do', async () => {
  const calls = fakeApi({
    ...base,
    [LEVERAGE]: [[409, { error: { code: 'leverage_in_use', message: 'Close your position first.', trace_id: 'x' } }], [202, { status: 'pending' }]],
  })
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByRole('button', { name: 'Leverage 10x' }))
  const popup = within(screen.getByRole('dialog', { name: 'Adjust leverage' }))
  const slider = popup.getByRole('slider', { name: 'Leverage' })
  expect(slider).toHaveValue('10')
  expect(slider).toHaveFocus() // The arrow keys work at once.
  expect(popup.getByRole('button', { name: 'Confirm' })).toBeDisabled() // Nothing has changed yet.

  fireEvent.change(slider, { target: { value: '25' } })
  expect(popup.getByLabelText('Leverage in x')).toHaveValue('25')
  // 1,000 USDT at 25x, minus the fee of 0.05% of the position.
  expect(popup.getByText('24,691.35 USDT')).toBeInTheDocument()
  // The margin is 4% of the position, and 0.5% must be left.
  expect(popup.getByText('3.5%')).toBeInTheDocument()

  await userEvent.click(popup.getByRole('button', { name: 'Confirm' }))
  expect(calls[0]?.body).toEqual({ leverage: 25 })
  expect(await popup.findByRole('alert')).toHaveTextContent('Close your position first.')

  await userEvent.click(popup.getByRole('button', { name: 'Confirm' }))
  await waitFor(() => { expect(screen.queryByRole('dialog')).not.toBeInTheDocument() })
})

test('leverage can also be typed or changed in steps, but never beyond the limits', async () => {
  const calls = fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByRole('button', { name: 'Leverage 10x' }))
  const field = screen.getByLabelText('Leverage in x')
  const confirm = screen.getByRole('button', { name: 'Confirm' })
  for (const [text, ok] of [['51', false], ['0', false], ['2.5', false], ['50', true]] as const) {
    await userEvent.clear(field)
    expect(confirm).toBeDisabled()
    await userEvent.type(field, text)
    expect(confirm.hasAttribute('disabled'), text).toBe(!ok)
  }
  expect(screen.getByRole('button', { name: 'More leverage' })).toBeDisabled()
  await userEvent.click(screen.getByRole('button', { name: 'Less leverage' }))
  expect(field).toHaveValue('49')

  // Leaving the popup changes nothing.
  await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(calls).toHaveLength(0)
  await userEvent.click(screen.getByRole('button', { name: 'Leverage 10x' }))
  expect(screen.getByRole('slider', { name: 'Leverage' })).toHaveValue('10')
})

test('the popup says why leverage cannot change now', async () => {
  fakeApi({ ...base, [OPEN]: [200, page(order)] })
  renderAt('/trade/BTCUSDT-PERP')
  await screen.findByRole('tab', { name: 'Open orders (1)' })
  await userEvent.click(await screen.findByRole('button', { name: 'Leverage 10x' }))
  fireEvent.change(screen.getByRole('slider', { name: 'Leverage' }), { target: { value: '20' } })
  expect(screen.getByText(/Close your position and cancel your orders in BTCUSDT-PERP first/)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Confirm' })).toBeDisabled()
})

test('prices start at the last price, and come from the book on request', async () => {
  fakeApi({ ...base, 'GET /api/v1/markets': [200, [{ ...market, last_price: '60001.5' }]] })
  renderAt('/trade/BTCUSDT-PERP')
  const [buy, sell] = [await side('Buy'), await side('Sell')]
  expect(buy.getByLabelText('Price in USDT')).toHaveValue('60001.5')

  // The best price on their own side of the book, so that the order waits there.
  await userEvent.click(await buy.findByRole('button', { name: /^BBO/ }))
  expect(buy.getByLabelText('Price in USDT')).toHaveValue('59500.0')
  expect(sell.getByLabelText('Price in USDT')).toHaveValue('60001.5')
  await userEvent.click(sell.getByRole('button', { name: /^BBO/ }))
  expect(sell.getByLabelText('Price in USDT')).toHaveValue('60100.0')

  // A click in the book is for both.
  await userEvent.click(within(screen.getByRole('region', { name: 'Order book' })).getByRole('button', { name: /60100\.0/ }))
  expect(buy.getByLabelText('Price in USDT')).toHaveValue('60100.0')
})

test('reduce-only offers the size of the position, and only against it', async () => {
  const position = {
    symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.200', entry_price: '60000.0', mark_price: '60000.0', margin: '1200.000000',
    unrealized_pnl: '0.000000', liquidation_price: '54271.3', leverage: 10, take_profit: null, stop_loss: null, closing: false,
  }
  const calls = fakeApi({
    ...base,
    'GET /api/v1/account': [200, { available: '0.000000', in_orders: '0.000000', in_positions: '1200.000000', positions: [position], leverage: {} }],
    [PLACE]: [202, { id: 'o1', status: 'pending' }],
  })
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByLabelText('Reduce-only'))
  const [buy, sell] = [await side('Buy'), await side('Sell')]
  expect(screen.getByLabelText('Cost of Buy / Long')).toHaveTextContent('Max0 BTC')
  expect(buy.getByRole('slider')).toBeDisabled()
  expect(screen.getByLabelText('Cost of Sell / Short')).toHaveTextContent('Max0.2 BTC')
  expect(screen.getByLabelText('Cost of Sell / Short')).not.toHaveTextContent('fees')
  fireEvent.change(sell.getByRole('slider'), { target: { value: '50' } })
  expect(sell.getByLabelText('Size in BTC')).toHaveValue('0.100')
  await userEvent.click(sell.getByRole('button', { name: 'Sell / Short' }))
  expect(calls[0]?.body).toEqual({ symbol: 'BTCUSDT-PERP', side: 'sell', type: 'limit', price: '60000.0', quantity: '0.100', reduce_only: true })
})

async function connected() {
  await waitFor(() => {
    expect(FakeSocket.all.length).toBeGreaterThan(0)
  })
  const socket = FakeSocket.last()
  act(() => {
    socket.open()
  })
  return socket
}

function send(socket: FakeSocket, channel: string, data: unknown) {
  act(() => {
    socket.receive({ type: 'data', channel, data })
  })
}
const news = (socket: FakeSocket, data: unknown) => {
  send(socket, 'account', data)
}

test('the market changes without asking the API again', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  const book = await screen.findByRole('region', { name: 'Order book' })
  expect(await within(book).findByText('60,100.0')).toBeInTheDocument()
  const socket = await connected()

  send(socket, 'book:BTCUSDT-PERP', { bids: [], asks: [['60200.0', '1.000']] })
  expect(await within(book).findByText('60,200.0')).toBeInTheDocument()
  expect(within(book).queryByText('60,100.0')).not.toBeInTheDocument()

  send(socket, 'ticker:BTCUSDT-PERP', { index_price: '60010.0', mark_price: '60020.0', last_price: '60030.0', funding_rate: '-0.000200', next_funding_at: null })
  expect(await within(screen.getByRole('region', { name: 'Market prices' })).findByText('60,030.0')).toBeInTheDocument()
  expect(screen.getByText('Shorts pay longs')).toBeInTheDocument()

  const trade = { id: '9', price: '60030.0', quantity: '0.250', side: 'sell', time: '2026-01-02T03:04:05Z' }
  send(socket, 'trades:BTCUSDT-PERP', trade)
  send(socket, 'trades:BTCUSDT-PERP', trade) // The same trade again changes nothing.
  expect(await screen.findAllByText('0.250')).toHaveLength(1)
})

test('an old answer of the API cannot undo a newer live message', async () => {
  fakeApi({ ...base, [OPEN]: [200, page(order)] })
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByRole('tab', { name: /^Open orders/ }))
  const orders = screen.getByRole('region', { name: 'Open orders' })
  expect(await within(orders).findByText('Open')).toBeInTheDocument()
  news(await connected(), { type: 'order', order: { ...order, version: 5, status: 'filled', filled: '0.100' } })
  expect(await within(orders).findByText('You have no open orders.')).toBeInTheDocument()
})

test('balances arrive live, and lost updates are announced', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  const socket = await connected()
  await screen.findByText('1,000.00 USDT', { selector: '[aria-label="New order"] *' })
  news(socket, { type: 'account', account: { available: '7.000000', in_orders: '0.000000', in_positions: '0.000000', positions: [], leverage: {} } })
  expect(await screen.findByText('7.00 USDT', { selector: '[aria-label="New order"] *' })).toBeInTheDocument()

  act(() => {
    socket.close()
  })
  expect(await screen.findByText(/Live updates are interrupted/, {}, { timeout: 3000 })).toBeInTheDocument()
  // It connects again by itself and loads the current state.
  await waitFor(() => { expect(FakeSocket.last()).not.toBe(socket) }, { timeout: 3000 })
  await connected()
  await waitFor(() => { expect(screen.queryByText(/Live updates are interrupted/)).not.toBeInTheDocument() })
  expect(await screen.findByText('1,000.00 USDT', { selector: '[aria-label="New order"] *' })).toBeInTheDocument()
})

test('a market that does not exist is explained', async () => {
  fakeApi(base)
  renderAt('/trade/DOGE')
  expect(await screen.findByText('There is no such market')).toBeInTheDocument()
})

test('on a phone, one side of the form is shown at a time', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  const isShown = async (name: 'Buy' | 'Sell') => !(await screen.findByRole('group', { name: `${name} order` })).closest('.max-sm\\:hidden')
  expect([await isShown('Buy'), await isShown('Sell')]).toEqual([true, false])
  await userEvent.click(screen.getByRole('radio', { name: 'Sell' }))
  expect([await isShown('Buy'), await isShown('Sell')]).toEqual([false, true])
})

test('plus adds one to the leverage', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByRole('button', { name: 'Leverage 10x' }))
  await userEvent.click(screen.getByRole('button', { name: 'More leverage' }))
  expect(screen.getByLabelText('Leverage in x')).toHaveValue('11')
})
