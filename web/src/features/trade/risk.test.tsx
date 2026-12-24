import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'
import { fakeApi, renderAt } from '../../test/render'
import { FakeSocket } from '../../test/socket'
import { marginRatio } from './risk'

vi.mock('./Chart', () => ({ default: () => null }))

const market = {
  symbol: 'BTCUSDT-PERP', price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maintenance_rate: '0.005000', maker_fee: '0.000200', taker_fee: '0.000500', index_price: '60000.0', mark_price: '60000.0', last_price: null, funding_rate: '0.000100', next_funding_at: null,
}
const position = {
  symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', entry_price: '60000.0', mark_price: '60000.0', margin: '600.000000',
  unrealized_pnl: '0.000000', liquidation_price: '54271.3', leverage: 10,
}
const account = { available: '0.000000', in_orders: '0.000000', in_positions: '600.000000', positions: [position], leverage: {} }
const liquidation = {
  id: 'l1', symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', entry_price: '60000.0', margin: '600.000000', mark_price: '54271.3',
  closed: '0.100', close_price: '54500.0', realized_pnl: '-550.000000', insured: '0.000000', fee: '27.250000', returned: '22.750000',
  finished: true, created_at: '2026-01-02T03:04:05Z',
}
const base = {
  'GET /api/v1/me': [200, { id: '1', email: 'ana@example.com', verified: true }] as [number, unknown],
  'GET /api/v1/account': [200, account] as [number, unknown],
  'GET /api/v1/markets': [200, [market]] as [number, unknown],
  'GET /api/v1/markets/BTCUSDT-PERP/book': [200, { bids: [], asks: [] }] as [number, unknown],
  'GET /api/v1/markets/BTCUSDT-PERP/trades': [200, []] as [number, unknown],
  'GET /api/v1/orders?state=open&symbol=BTCUSDT-PERP': [200, { items: [], next: null }] as [number, unknown],
}

async function live() {
  await waitFor(() => FakeSocket.last())
  const socket = FakeSocket.last()
  act(() => {
    socket.open()
  })
  return (data: unknown) => {
    act(() => {
      socket.receive({ type: 'data', channel: 'account', data })
    })
  }
}

test('the margin ratio is 100% where the engine liquidates', () => {
  // 0.5% of 6,000 is 30, and all 600 of the margin are left.
  expect(marginRatio(position, '0.005000')).toBeCloseTo(5)
  expect(marginRatio({ ...position, mark_price: '54271.3', unrealized_pnl: '-572.870000' }, '0.005000')).toBeCloseTo(100, 0)
  expect(marginRatio({ ...position, mark_price: '53000.0', unrealized_pnl: '-700.000000' }, '0.005000')).toBe(100)
})

test('risk grows while the price falls', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  const news = await live()
  const table = screen.getByRole('region', { name: 'Positions' })
  expect(await within(table).findByText('5%')).toBeInTheDocument()

  const worse = { ...position, mark_price: '54500.0', unrealized_pnl: '-550.000000' }
  news({ type: 'account', account: { ...account, positions: [worse] } })
  expect(await within(table).findByText(/^54%/)).toHaveTextContent('Close to liquidation')
})

test('a liquidation is explained on every page until the notice is closed', async () => {
  fakeApi({ ...base, 'GET /api/v1/orders': [200, { items: [], next: null }] })
  renderAt('/history/orders')
  await screen.findByText("You haven't placed any orders yet.")
  const news = await live()

  news({ type: 'liquidation', liquidation: { ...liquidation, finished: false, closed: '0.000', close_price: null } })
  expect(await screen.findByRole('alert')).toHaveTextContent('Your long position in BTCUSDT-PERP is being liquidated')

  news({ type: 'liquidation', liquidation })
  const notice = await screen.findByRole('alert')
  expect(notice).toHaveTextContent('Your long position of 0.1 in BTCUSDT-PERP was liquidated')
  expect(notice).toHaveTextContent('54,271.3')
  expect(notice).toHaveTextContent('54,500.0')
  expect(notice).toHaveTextContent('-550.00 USDT')
  expect(notice).toHaveTextContent('27.25 USDT')
  expect(notice).toHaveTextContent('22.75 USDT')

  await userEvent.click(within(notice).getByRole('button', { name: 'Close this notice' }))
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

test('history lists liquidations, also those that the insurance fund paid for', async () => {
  const large = { ...liquidation, id: 'l2', realized_pnl: '-610.000000', insured: '10.000000', fee: '0.000000', returned: '0.000000' }
  fakeApi({ ...base, 'GET /api/v1/liquidations': [200, { items: [large, liquidation], next: null }] })
  renderAt('/history/liquidations')
  expect(await screen.findByText('-610.00 USDT')).toBeInTheDocument()
  expect(screen.getByRole('cell', { name: '10.00 USDT' })).toBeInTheDocument()
  expect(screen.getByRole('cell', { name: '27.25 USDT' })).toBeInTheDocument()
})

test('the closing order cannot be cancelled', async () => {
  const order = {
    id: 'l1', symbol: 'BTCUSDT-PERP', side: 'sell', type: 'market', price: '0.0', quantity: '0.100', filled: '0.040',
    status: 'partially_filled', reason: 'liquidation', reduce_only: true, version: 1, created_at: '2026-01-02T03:04:05Z',
  }
  fakeApi({ ...base, 'GET /api/v1/orders?state=open&symbol=BTCUSDT-PERP': [200, { items: [order], next: null }] })
  renderAt('/trade/BTCUSDT-PERP')
  await userEvent.click(await screen.findByRole('tab', { name: /^Open orders/ }))
  const orders = screen.getByRole('region', { name: 'Open orders' })
  expect(await within(orders).findByText(/Liquidation/)).toBeInTheDocument()
  expect(within(orders).queryByRole('button', { name: /Cancel/ })).not.toBeInTheDocument()
})

// The message comes directly from the engine, before the worker has saved it.
test('an open history page asks again after the worker had time to save', async () => {
  const paid = {
    id: '1', symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', amount: '-0.600000', rate: '0.000100', mark_price: '60000.0', created_at: '2026-01-02T08:00:00Z',
  }
  const routes = { ...base, 'GET /api/v1/funding': [200, { items: [], next: null }] as [number, unknown] }
  fakeApi(routes)
  renderAt('/history/funding')
  await screen.findByText(/no funding payments yet/)
  const news = await live()
  news({ type: 'funding', funding: paid })
  await new Promise((done) => setTimeout(done, 200))
  fakeApi({ ...routes, 'GET /api/v1/funding': [200, { items: [paid], next: null }] }) // Now it is saved.
  expect(await screen.findByText('Long 0.1', {}, { timeout: 3000 })).toBeInTheDocument()
})
