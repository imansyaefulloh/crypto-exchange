import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderAt } from '../../test/render'

const me = { 'GET /api/v1/me': [200, { id: '1', email: 'ana@example.com', verified: true }] as [number, unknown] }
const order = {
  id: 'o1', symbol: 'BTCUSDT-PERP', side: 'sell', type: 'limit', price: '61000.0', quantity: '0.100', filled: '0.000',
  status: 'rejected', reason: 'insufficient_margin', created_at: '2026-01-02T03:04:05Z',
}
const fill = {
  id: '7', order_id: 'o1', symbol: 'ETHUSDT-PERP', side: 'buy', price: '3000.00', quantity: '0.50', fee: '0.750000',
  realized_pnl: '-12.500000', role: 'taker', created_at: '2026-01-02T03:04:05Z',
}

test('shows orders with a reason, and fills with their fee', async () => {
  fakeApi({
    ...me,
    'GET /api/v1/orders': [200, { items: [order], next: null }],
    'GET /api/v1/fills': [200, { items: [fill], next: '7' }],
    'GET /api/v1/fills?before=7': [200, { items: [{ ...fill, id: '6', realized_pnl: '3.000000' }], next: null }],
  })
  renderAt('/history')

  expect(await screen.findByText('Rejected')).toBeInTheDocument()
  expect(screen.getByText(/enough available balance/)).toBeInTheDocument()

  await userEvent.click(screen.getByRole('link', { name: 'Fills' }))
  expect(await screen.findByRole('cell', { name: '0.75 USDT' })).toBeInTheDocument()
  expect(screen.getByRole('cell', { name: '-12.50 USDT' })).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Show older' }))
  expect(await screen.findByRole('cell', { name: '+3.00 USDT' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Show older' })).not.toBeInTheDocument()
})

test('empty and failing lists say so', async () => {
  fakeApi({
    ...me,
    'GET /api/v1/orders': [200, { items: [], next: null }],
    'GET /api/v1/fills': [503, apiError('unavailable', 'Try again in a moment.')],
  })
  renderAt('/history/orders')
  expect(await screen.findByText("You haven't placed any orders yet.")).toBeInTheDocument()

  await userEvent.click(screen.getByRole('link', { name: 'Fills' }))
  expect(await screen.findByRole('alert')).toHaveTextContent('Try again in a moment.')
})

test('funding shows both directions', async () => {
  const paid = {
    id: '2', symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', amount: '-0.600000', rate: '0.000100', mark_price: '60000.0', created_at: '2026-01-02T08:00:00Z',
  }
  const received = { ...paid, id: '1', side: 'short', amount: '0.600000' }
  fakeApi({ ...me, 'GET /api/v1/funding': [200, { items: [paid, received], next: null }] })
  renderAt('/history/funding')
  expect((await screen.findByText('Long 0.1')).closest('tr')).toHaveTextContent('60,000.00.0100%-0.60 USDT')
  expect(screen.getByText('Short 0.1').closest('tr')).toHaveTextContent('+0.60 USDT')
})

const markets = {
  'GET /api/v1/markets': [200, [{ symbol: 'BTCUSDT-PERP' }, { symbol: 'ETHUSDT-PERP' }]] as [number, unknown],
}

test('a market can be chosen, and stays chosen in the other lists', async () => {
  fakeApi({
    ...me,
    ...markets,
    'GET /api/v1/orders': [200, { items: [order], next: null }],
    'GET /api/v1/orders?symbol=ETHUSDT-PERP': [200, { items: [], next: null }],
    'GET /api/v1/fills?symbol=ETHUSDT-PERP': [200, { items: [fill], next: '7' }],
    'GET /api/v1/fills?symbol=ETHUSDT-PERP&before=7': [200, { items: [{ ...fill, id: '6', role: 'maker' }], next: null }],
  })
  renderAt('/history/orders')
  expect(await screen.findByText('Rejected')).toBeInTheDocument()
  expect(await screen.findByRole('button', { name: 'All markets' })).toHaveAttribute('aria-pressed', 'true')

  await userEvent.click(screen.getByRole('button', { name: 'ETHUSDT-PERP' }))
  expect(await screen.findByText('Nothing here for ETHUSDT-PERP.')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'ETHUSDT-PERP' })).toHaveAttribute('aria-pressed', 'true')

  await userEvent.click(screen.getByRole('link', { name: 'Fills' }))
  expect(await screen.findByText('Taker')).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Show older' }))
  expect(await screen.findByText('Maker')).toBeInTheDocument()
})

test('a list that is empty only because of the market can show all markets', async () => {
  fakeApi({
    ...me,
    ...markets,
    'GET /api/v1/orders': [200, { items: [order], next: null }],
    'GET /api/v1/orders?symbol=ETHUSDT-PERP': [200, { items: [], next: null }],
  })
  renderAt('/history/orders?market=ETHUSDT-PERP')
  await userEvent.click(await screen.findByRole('button', { name: 'Show all markets' }))
  expect(await screen.findByText('Rejected')).toBeInTheDocument()
})

test('a market in the address that does not exist is ignored', async () => {
  fakeApi({
    ...me,
    ...markets,
    'GET /api/v1/orders': [200, { items: [order], next: null }],
    'GET /api/v1/orders?symbol=NOPE': [200, { items: [], next: null }],
  })
  renderAt('/history/orders?market=NOPE')
  expect(await screen.findByText('Rejected')).toBeInTheDocument()
})

test('totals say which rows they include', async () => {
  fakeApi({
    ...me,
    'GET /api/v1/fills': [200, { items: [fill], next: '7' }],
    'GET /api/v1/fills?before=7': [200, { items: [{ ...fill, id: '6', realized_pnl: '20.000000' }], next: null }],
  })
  renderAt('/history/fills')
  const totals = await screen.findByRole('group', { name: 'Totals' })
  expect(totals).toHaveTextContent('Sum of the newest 1')
  expect(totals).toHaveTextContent('Realized PnL-12.50 USDT')
  expect(totals).toHaveTextContent('Fees0.75 USDT')
  expect(totals).toHaveTextContent('After fees-13.25 USDT')

  await userEvent.click(screen.getByRole('button', { name: 'Show older' }))
  expect(await screen.findByText('Sum of everything')).toBeInTheDocument()
  expect(totals).toHaveTextContent('After fees+6.00 USDT')
})

test('rows are grouped by day and lead to their market', async () => {
  const today = new Date().toISOString()
  fakeApi({ ...me, 'GET /api/v1/orders': [200, { items: [{ ...order, id: 'o2', created_at: today }, order], next: null }] })
  renderAt('/history/orders')
  expect(await screen.findByRole('rowheader', { name: 'Today' })).toBeInTheDocument()
  expect(screen.getAllByRole('rowheader')).toHaveLength(2)
  expect(screen.getAllByRole('link', { name: 'BTCUSDT-PERP' })[0]).toHaveAttribute('href', '/trade/BTCUSDT-PERP')
})

test('an empty list leads to trading, and a failed one can be tried again', async () => {
  fakeApi({
    ...me,
    'GET /api/v1/orders': [[503, apiError('unavailable', 'Try later.')], [200, { items: [], next: null }]],
  })
  renderAt('/history/orders')
  await userEvent.click(await screen.findByRole('button', { name: 'Try again' }))
  expect(await screen.findByText("You haven't placed any orders yet.")).toBeInTheDocument()
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Start trading' })).toHaveAttribute('href', '/trade')
})

test('a liquidation shows where the margin went', async () => {
  const liquidation = {
    id: 'l1', symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', entry_price: '50215.4', margin: '502.154000', mark_price: '45385.0',
    closed: '0.100', close_price: '45430.5', realized_pnl: '-478.490000', insured: '0.000000', fee: '22.715250', returned: '0.948750',
    finished: true, created_at: '2026-01-02T03:04:05Z',
  }
  fakeApi({ ...me, 'GET /api/v1/liquidations': [200, { items: [liquidation, { ...liquidation, id: 'l0', finished: false, close_price: null }], next: null }] })
  renderAt('/history/liquidations')
  const [done, running] = (await screen.findAllByRole('cell', { name: 'Long 0.1' })).map((cell) => cell.closest('tr'))
  expect(done).toHaveTextContent('45,430.5')
  expect(done).toHaveTextContent('0.94875 USDT')
  expect(running).toHaveTextContent('In progress')
  expect(screen.getByRole('group', { name: 'Totals' })).toHaveTextContent('Returned1.8975 USDT')
})

test('no liquidations is good news, and not a reason to start trading', async () => {
  fakeApi({ ...me, 'GET /api/v1/liquidations': [200, { items: [], next: null }] })
  renderAt('/history/liquidations')
  expect(await screen.findByText('None of your positions has been liquidated.')).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Start trading' })).not.toBeInTheDocument()
})

test('funding totals keep both directions apart', async () => {
  const received = {
    id: '1', symbol: 'BTCUSDT-PERP', side: 'short', quantity: '0.100', amount: '0.600000', rate: '0.000100', mark_price: '60000.0', created_at: '2026-01-02T08:00:00Z',
  }
  fakeApi({
    ...me,
    'GET /api/v1/funding': [200, { items: [received], next: '1' }],
    'GET /api/v1/funding?before=1': [200, { items: [{ ...received, id: '0', amount: '-1.000000' }], next: null }],
  })
  renderAt('/history/funding')
  const totals = await screen.findByRole('group', { name: 'Totals' })
  expect(totals).toHaveTextContent('Received0.60 USDTPaid0.00 USDTTogether+0.60 USDT')
  await userEvent.click(screen.getByRole('button', { name: 'Show older' }))
  expect(await screen.findByText('Sum of everything')).toBeInTheDocument()
  expect(totals).toHaveTextContent('Received0.60 USDTPaid1.00 USDTTogether-0.40 USDT')
})
