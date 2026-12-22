import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { fakeApi, renderAt } from '../../test/render'

const market = {
  symbol: 'BTCUSDT-PERP', price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maker_fee: '0.000200', taker_fee: '0.000500', index_price: '60000.0', mark_price: '60000.0',
}
const order = {
  id: 'o1', symbol: 'BTCUSDT-PERP', side: 'buy', type: 'limit', price: '59000.0', quantity: '0.100', filled: '0.000',
  status: 'open', reason: '', created_at: '2026-01-02T03:04:05Z',
}
const page = (...items: unknown[]) => ({ items, next: null })
const OPEN = 'GET /api/v1/orders?state=open&symbol=BTCUSDT-PERP'
const RECENT = 'GET /api/v1/orders?symbol=BTCUSDT-PERP'
const PLACE = 'POST /api/v1/orders'
const base = {
  'GET /api/v1/me': [200, { id: '1', email: 'ana@example.com', verified: true }] as [number, unknown],
  'GET /api/v1/account': [200, { available: '1000.000000', in_orders: '0.000000', in_positions: '0.000000', positions: [], leverage: {} }] as [number, unknown],
  'GET /api/v1/markets': [200, [market, { ...market, symbol: 'ETHUSDT-PERP' }]] as [number, unknown],
  'GET /api/v1/markets/BTCUSDT-PERP/book': [200, { bids: [['59500.0', '1.500']], asks: [['60100.0', '0.200']] }] as [number, unknown],
  [OPEN]: [200, page()] as [number, unknown],
}

async function fill(price: string, quantity: string) {
  await userEvent.type(await screen.findByLabelText('Price in USDT'), price)
  await userEvent.type(screen.getByLabelText('Quantity in BTC'), quantity)
}

test('the form shows the cost before an order is sent', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')

  await fill('59000', '0.1')

  const buy = screen.getByLabelText('Cost of Buy / Long')
  expect(buy).toHaveTextContent('Margin590.00 USDT')
  expect(buy).toHaveTextContent('Fee, at most2.95 USDT')
  // A sell could fill at the best buy price, 59,500.
  expect(screen.getByLabelText('Cost of Sell / Short')).toHaveTextContent('Margin595.00 USDT')
})

test('an order is pending until the engine accepts it, and can be cancelled', async () => {
  const calls = fakeApi({
    ...base,
    [OPEN]: [[200, page()], [200, page(order)], [200, page()]],
    [RECENT]: [[200, page()], [200, page()], [200, page(order)]],
    [PLACE]: [202, { id: 'o1', status: 'pending' }],
    'DELETE /api/v1/orders/o1': [202, { status: 'pending' }],
  })
  renderAt('/trade/BTCUSDT-PERP')
  await fill('59000', '0.1')

  await userEvent.click(screen.getByRole('button', { name: 'Buy / Long' }))

  const orders = screen.getByRole('region', { name: 'Open orders' })
  expect(await within(orders).findByText('Pending')).toBeInTheDocument()
  expect(calls[0]?.body).toEqual({ symbol: 'BTCUSDT-PERP', side: 'buy', type: 'limit', price: '59000', quantity: '0.1', reduce_only: false })
  expect(await within(orders).findByText('Open', {}, { timeout: 3000 })).toBeInTheDocument()

  await userEvent.click(within(orders).getByRole('button', { name: 'Cancel' }))
  expect(await within(orders).findByText('You have no open orders.')).toBeInTheDocument()
})

test('a rejected order says what to do next', async () => {
  fakeApi({
    ...base,
    [RECENT]: [200, page({ ...order, status: 'rejected', reason: 'insufficient_margin' })],
    [PLACE]: [202, { id: 'o1', status: 'pending' }],
  })
  renderAt('/trade/BTCUSDT-PERP')
  await fill('59000', '5')

  await userEvent.click(screen.getByRole('button', { name: 'Sell / Short' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('Deposit more or choose a smaller quantity.')
})

test('bad numbers are explained and cannot be sent', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  await fill('59000.55', '0.1')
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
    unrealized_pnl: '-100.000000', liquidation_price: '54271.3', leverage: 10,
  }
  const short = { ...position, symbol: 'ETHUSDT-PERP', side: 'short', unrealized_pnl: '5.000000', liquidation_price: null }
  fakeApi({
    ...base,
    'GET /api/v1/account': [200, { available: '1.000000', in_orders: '0.000000', in_positions: '1200.000000', positions: [position, short], leverage: {} }],
  })
  renderAt('/trade/BTCUSDT-PERP')

  const rows = within(await screen.findByRole('region', { name: 'Positions' }))
  expect((await rows.findByText('Long 10x')).closest('tr')).toHaveTextContent('60,000.059,000.054,271.3600.00 USDT-100.00 USDTClose')
  expect(rows.getByText('Short 10x').closest('tr')).toHaveTextContent('None600.00 USDT+5.00 USDTClose')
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
  await userEvent.type(screen.getByLabelText('Quantity in BTC'), '0.1')

  // 0.1 BTC at 60,600 with 20x leverage.
  expect(await screen.findByText('Leverage 20x')).toBeInTheDocument()
  expect(screen.getByLabelText('Cost of Buy / Long')).toHaveTextContent('Margin303.00 USDT')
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

test('leverage can be changed, and a refusal says what to do', async () => {
  const calls = fakeApi({
    ...base,
    'PUT /api/v1/markets/BTCUSDT-PERP/leverage': [409, { error: { code: 'leverage_in_use', message: 'Close your position first.', trace_id: 'x' } }],
  })
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByText('Leverage 10x'))
  await userEvent.type(screen.getByLabelText('New leverage'), '51')
  expect(screen.getByRole('button', { name: 'Change leverage' })).toBeDisabled()
  await userEvent.type(screen.getByLabelText('New leverage'), '{Backspace}')
  await userEvent.click(screen.getByRole('button', { name: 'Change leverage' }))
  expect(calls[0]?.body).toEqual({ leverage: 5 })
  expect(await screen.findByRole('alert')).toHaveTextContent('Close your position first.')
})
