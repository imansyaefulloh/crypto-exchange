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
  expect(await screen.findByText('0.75 USDT')).toBeInTheDocument()
  expect(screen.getByText('-12.50 USDT')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Show older' }))
  expect(await screen.findByText(/^\+3\.00 USDT$/)).toBeInTheDocument()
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
