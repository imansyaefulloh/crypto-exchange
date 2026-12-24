import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'
import { apiError, fakeApi, renderAt } from './test/render'
import { FakeSocket } from './test/socket'

/** Answers only the question whether the exchange is ready. */
function readiness(answer: () => Promise<Response>) {
  vi.stubGlobal('fetch', (url: string) => (url === '/readyz' ? answer() : Promise.reject(new TypeError('failed'))))
}
const respondWith = (status: number, body: string) => () => Promise.resolve(new Response(body, { status }))

test('says the exchange is running when the API is ready', async () => {
  readiness(respondWith(200, '{"status":"ok"}'))
  renderAt('/')
  expect(await screen.findByText('The exchange is running')).toBeInTheDocument()
})

test('says the database is unavailable when the API is not ready', async () => {
  readiness(respondWith(503, '{"status":"unavailable"}'))
  renderAt('/')
  expect(await screen.findByText('The API is up, but its database is not')).toBeInTheDocument()
})

test.each([
  ['the network fails', () => Promise.reject(new TypeError('failed'))],
  // The proxy answers for an API that is down, and its answer is not JSON.
  ['the proxy reports a bad gateway', respondWith(502, '<html>Bad Gateway</html>')],
  ['the proxy itself returns 503', respondWith(503, '<html>Busy</html>')],
])('says the API is unreachable when %s', async (_, answer) => {
  readiness(answer)
  renderAt('/')
  expect(await screen.findByText('The API cannot be reached')).toBeInTheDocument()
})

test('always says that prices and money are simulated', () => {
  readiness(respondWith(200, '{"status":"ok"}'))
  renderAt('/')
  expect(screen.getByRole('note')).toHaveTextContent('Simulation only. Prices and balances are made up, and no real money is involved.')
})

type Reply = [number, unknown]
const market = (symbol: string, last: string | null) => ({
  symbol, price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maintenance_rate: '0.005000', maker_fee: '0.000200', taker_fee: '0.000500', index_price: '60000.0', mark_price: '60000.0', last_price: last, funding_rate: '0.000100', next_funding_at: null,
})
const candle = (time: string, open: string, close: string) => ({ time, open, high: '62000.0', low: '59000.0', close, volume: '1.250' })
const base = {
  'GET /api/v1/markets': [200, [market('BTCUSDT-PERP', '61200.0'), market('ETHUSDT-PERP', null)]] as Reply,
  'GET /api/v1/markets/BTCUSDT-PERP/candles?interval=15m': [200, [candle('2026-01-02T11:45:00Z', '60000.0', '61000.0'), candle('2026-01-02T12:00:00Z', '61000.0', '61200.0')]] as Reply,
  'GET /api/v1/markets/ETHUSDT-PERP/candles?interval=15m': [200, []] as Reply,
  'GET /api/v1/markets/BTCUSDT-PERP/book': [200, { bids: [['59500.0', '3.000']], asks: [['60100.0', '0.200']] }] as Reply,
}

test('the markets show their last 24 hours, and follow live prices', async () => {
  fakeApi(base)
  renderAt('/')
  const table = within(await screen.findByRole('region', { name: 'Markets' }))
  const row = within(await table.findByRole('row', { name: /BTCUSDT/ }))
  expect(row.getByRole('cell', { name: '61,200.0' })).toBeInTheDocument()
  expect(await row.findByRole('cell', { name: '+2.00%' })).toBeInTheDocument()
  expect(row.getByRole('cell', { name: '2.500 BTC' })).toBeInTheDocument()
  expect(row.getByRole('link', { name: 'Trade BTCUSDT-PERP' })).toHaveAttribute('href', '/trade/BTCUSDT-PERP')

  await waitFor(() => { expect(FakeSocket.all.length).toBeGreaterThan(0) })
  act(() => {
    FakeSocket.last().open()
    FakeSocket.last().receive({
      type: 'data', channel: 'ticker:BTCUSDT-PERP',
      data: { index_price: '57000.0', mark_price: '57000.0', last_price: '57000.0', funding_rate: '0.000100', next_funding_at: null },
    })
  })
  expect(await row.findByRole('cell', { name: '57,000.0' })).toBeInTheDocument()
  expect(row.getByRole('cell', { name: '-5.00%' })).toBeInTheDocument()
})

test('a market without trades has no made-up numbers', async () => {
  fakeApi(base)
  renderAt('/')
  const row = within(await screen.findByRole('row', { name: /ETHUSDT/ }))
  expect(row.getAllByRole('cell', { name: '–' })).toHaveLength(5)
})

test('a visitor is invited, with the real fees and limits', async () => {
  fakeApi(base)
  renderAt('/')
  const main = within(screen.getByRole('main'))
  expect((await main.findAllByRole('link', { name: 'Create account' }))[0]).toHaveAttribute('href', '/register')
  expect(await main.findByText('Up to 50x leverage')).toBeInTheDocument()
  expect(main.getByText('0.02% maker, 0.05% taker')).toBeInTheDocument()
})

test('a trader sees their money instead of the invitation', async () => {
  const position = { symbol: 'BTCUSDT-PERP', unrealized_pnl: '-20.500000' }
  fakeApi({
    ...base,
    'GET /api/v1/me': [200, { id: '1', email: 'ana@example.com', verified: true }],
    'GET /api/v1/account': [200, { available: '1000.004321', in_orders: '50.000000', in_positions: '600.000000', positions: [position], leverage: {} }],
  })
  renderAt('/')
  const main = within(screen.getByRole('main'))
  expect(await main.findByText('1,629.50 USDT')).toBeInTheDocument()
  expect(main.getByRole('link', { name: 'Deposit' })).toHaveAttribute('href', '/wallet')
  expect(main.queryByRole('region', { name: 'How to start' })).not.toBeInTheDocument()
  expect(main.queryByRole('link', { name: 'Create account' })).not.toBeInTheDocument()
})

test('the page explains when the markets cannot be loaded', async () => {
  fakeApi({ 'GET /api/v1/markets': [500, apiError('internal', 'Something went wrong on our side.')] })
  renderAt('/')
  expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong on our side.')
})

test('a visitor can replay the day with their own leverage', async () => {
  fakeApi(base)
  renderAt('/')
  const lab = within(await screen.findByRole('region', { name: 'Would you have survived today?' }))
  // The price rose by 2%, from 60,000 to 61,200.
  expect(lab.getByRole('radio', { name: 'Long' })).toBeChecked()
  expect(lab.getByText('120.00 USDT')).toBeInTheDocument()
  expect(lab.getByRole('status')).toHaveTextContent('Still open')

  await userEvent.click(lab.getByRole('radio', { name: 'Short' }))
  expect(lab.getByText('80.00 USDT')).toBeInTheDocument()

  // At 50x, a long position ends at 59,095.5, and the price went down to 59,000.
  await userEvent.click(lab.getByRole('radio', { name: 'Long' }))
  fireEvent.change(lab.getByRole('slider', { name: 'Leverage' }), { target: { value: '50' } })
  expect(lab.getByRole('status')).toHaveTextContent('Liquidated within 15 minutes')
  expect(lab.queryByText(/^[1-9][\d.,]* USDT$/)).not.toBeInTheDocument()
})

test('without trades, there is no day to replay', async () => {
  fakeApi({ ...base, 'GET /api/v1/markets/BTCUSDT-PERP/candles?interval=15m': [200, []] })
  renderAt('/')
  expect(await screen.findByText('Up to 50x leverage')).toBeInTheDocument()
  expect(screen.queryByRole('region', { name: 'Would you have survived today?' })).not.toBeInTheDocument()
})
