import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'
import { fakeApi, renderAt } from '../../test/render'
import { FakeSocket } from '../../test/socket'
import { summarizeDay, type Candle } from './candles'
import { affordable } from './risk'
import { orderCost } from '../../lib/decimal'

vi.mock('./Chart', () => ({ default: () => null }))

type Reply = [number, unknown]
const market = {
  symbol: 'BTCUSDT-PERP', price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maintenance_rate: '0.005000', maker_fee: '0.000200', taker_fee: '0.000500', index_price: '60000.0', mark_price: '60000.0', last_price: '61200.0', funding_rate: '0.000100', next_funding_at: null,
}
const position = {
  symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', entry_price: '60000.0', mark_price: '60000.0', margin: '600.000000',
  unrealized_pnl: '-20.500000', liquidation_price: '54271.3', leverage: 10, take_profit: null, stop_loss: null, closing: false,
}
const account = (...positions: unknown[]) => ({ available: '1000.000000', in_orders: '50.000000', in_positions: '600.000000', positions, leverage: {} })
const candle = (time: string, open: string, high: string, low: string, volume: string): Candle => ({ time, open, high, low, close: open, volume })
const base = {
  'GET /api/v1/me': [200, { id: '1', email: 'ana@example.com', verified: true }] as Reply,
  'GET /api/v1/account': [200, account()] as Reply,
  'GET /api/v1/markets': [200, [market]] as Reply,
  'GET /api/v1/markets/BTCUSDT-PERP/book': [200, { bids: [['59500.0', '3.000'], ['59400.0', '0.500']], asks: [['60100.0', '0.200'], ['60200.0', '0.300']] }] as Reply,
  'GET /api/v1/markets/BTCUSDT-PERP/trades': [200, []] as Reply,
  'GET /api/v1/markets/BTCUSDT-PERP/candles?interval=15m': [200, [candle('2026-01-02T12:00:00Z', '60000.0', '62000.0', '59000.0', '1.250')]] as Reply,
  'GET /api/v1/orders?state=open&symbol=BTCUSDT-PERP': [200, { items: [], next: null }] as Reply,
}

test('the book adds the quantities up, starting at the best price', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  const book = within(await screen.findByRole('region', { name: 'Order book' }))
  const cells = (row: HTMLElement) => within(row).getAllByRole('cell').map((c) => c.textContent)
  const asks = within(await book.findByRole('rowgroup', { name: 'Sell orders' })).getAllByRole('row')
  const bids = within(book.getByRole('rowgroup', { name: 'Buy orders' })).getAllByRole('row')
  // The best prices are next to each other in the middle.
  expect(asks.map(cells)).toEqual([['60,200.0', '0.300', '0.500'], ['60,100.0', '0.200', '0.200']])
  expect(bids.map(cells)).toEqual([['59,500.0', '3.000', '3.000'], ['59,400.0', '0.500', '3.500']])
  expect(book.getByText('Buy 87.5%')).toBeInTheDocument()
  expect(book.getByText('12.5% Sell')).toBeInTheDocument()
})

test('the header shows what happened in the last 24 hours', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  const header = within(await screen.findByRole('region', { name: 'Market prices' }))
  expect(await header.findByText('+1,200.0 (+2.00%)')).toBeInTheDocument()
  expect(header.getByText('62,000.0')).toBeInTheDocument()
  expect(header.getByText('59,000.0')).toBeInTheDocument()
  expect(header.getByText('1.250')).toBeInTheDocument()
})

test('a day ends 24 hours before the newest candle', () => {
  const old = candle('2026-01-01T12:00:00Z', '1.0', '999.0', '0.1', '50.000')
  const first = candle('2026-01-01T12:15:00Z', '100.0', '120.0', '99.0', '1.100')
  const last = candle('2026-01-02T12:00:00Z', '110.0', '130.0', '9.0', '2.200')
  expect(summarizeDay([old, first, last])).toEqual({ open: '100.0', high: '130.0', low: '9.0', volume: '3.300' })
  expect(summarizeDay([])).toBeNull()
})

test('only one list is visible, and the arrow keys change it', async () => {
  fakeApi({ ...base, 'GET /api/v1/account': [200, account(position)], 'GET /api/v1/fills': [200, { items: [], next: null }] })
  renderAt('/trade/BTCUSDT-PERP')
  const positions = await screen.findByRole('tab', { name: 'Positions (1)' })
  expect(positions).toHaveAttribute('aria-selected', 'true')
  expect(screen.getByRole('region', { name: 'Positions' })).toBeInTheDocument()
  expect(screen.queryByRole('region', { name: 'Open orders' })).not.toBeInTheDocument()

  positions.focus()
  await userEvent.keyboard('{ArrowRight}')
  expect(screen.getByRole('tab', { name: 'Open orders (0)' })).toHaveFocus()
  expect(screen.getByText('You have no open orders.')).toBeInTheDocument()
  expect(screen.queryByRole('region', { name: 'Positions' })).not.toBeInTheDocument()

  await userEvent.click(screen.getByRole('tab', { name: 'Trade history' }))
  expect(await screen.findByText('None of your orders has been filled yet.')).toBeInTheDocument()
  await userEvent.keyboard('{Home}')
  expect(screen.getByRole('tab', { name: 'Positions (1)' })).toHaveFocus()
})

test('the account adds up everything the user has', async () => {
  fakeApi({ ...base, 'GET /api/v1/account': [200, account(position)] })
  renderAt('/trade/BTCUSDT-PERP')
  const panel = within(await screen.findByRole('region', { name: 'Account' }))
  // 1,000 + 50 + 600 − 20.50
  expect(await panel.findByText('1,629.50 USDT')).toBeInTheDocument()
  expect(panel.getByText('-20.50 USDT')).toBeInTheDocument()
})

test('the account stays hidden after a reload, until the user shows it again', async () => {
  fakeApi(base)
  const { unmount } = renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByRole('button', { name: 'Hide the account' }))
  // The same button brings it back, so a keyboard user stays where they are.
  expect(screen.getByRole('button', { name: 'Show the account' })).toHaveFocus()
  unmount()

  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByRole('button', { name: 'Show the account' }))
  expect(screen.getByRole('button', { name: 'Hide the account' })).toBeInTheDocument()
})

test('the account can be hidden when the browser stores nothing', async () => {
  vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('blocked') })
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('blocked') })
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByRole('button', { name: 'Hide the account' }))
  expect(screen.getByRole('button', { name: 'Show the account' })).toBeInTheDocument()
})

test('the slider chooses a quantity that the user can pay for', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  const buy = within(await screen.findByRole('group', { name: 'Buy order' }))
  await userEvent.clear(buy.getByLabelText('Price in USDT'))
  await userEvent.type(buy.getByLabelText('Price in USDT'), '60000')
  const slider = buy.getByRole('slider', { name: 'Part of the maximum size' })
  expect(slider).toHaveValue('0')
  fireEvent.change(slider, { target: { value: '50' } })
  // 0.001 BTC costs 6.03 USDT with 10x leverage and the fee, so 500 pay for 82 of them.
  expect(buy.getByLabelText('Size in BTC')).toHaveValue('0.082')
  await userEvent.clear(buy.getByLabelText('Size in BTC'))
  expect(slider).toHaveValue('0')
})

test('the most that somebody can afford is never too much', () => {
  for (const [money, price, leverage] of [[1_000_000_000n, 600_000n, 10], [999_999n, 600_000n, 1], [123_456_789n, 612_345n, 50]] as const) {
    const lots = affordable(money, price, leverage, '0.000500')
    const cost = (n: bigint) => { const c = orderCost(price, n, leverage, '0.000500'); return c.margin + c.fee }
    expect(cost(lots) <= money).toBe(true)
    expect(cost(lots + 2n) > money).toBe(true)
  }
  expect(affordable(1n, 600_000n, 10, '0.000500')).toBe(0n)
  expect(affordable(100n, 0n, 10, '0.000500')).toBe(0n)
})

test('an order shows where the new position would be liquidated', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  const buy = within(await screen.findByRole('group', { name: 'Buy order' }))
  await userEvent.clear(buy.getByLabelText('Price in USDT'))
  await userEvent.type(buy.getByLabelText('Price in USDT'), '60000')
  await userEvent.type(buy.getByLabelText('Size in BTC'), '0.01')
  expect(screen.getByLabelText('Cost of Buy / Long')).toHaveTextContent('Liq. price54,271.3')
  // The exact fee is 0.30 USDT, and the margin 60.
  expect(screen.getByLabelText('Cost of Buy / Long')).toHaveTextContent('Cost60.30 USDTFees up to0.30 USDT')
  // With a position, the result depends on both together.
  await waitFor(() => { expect(FakeSocket.all.length).toBeGreaterThan(0) })
  act(() => {
    FakeSocket.last().open()
    FakeSocket.last().receive({ type: 'data', channel: 'account', data: { type: 'account', account: account(position) } })
  })
  await waitFor(() => { expect(screen.getByLabelText('Cost of Buy / Long')).toHaveTextContent('Liq. price–') })
})
