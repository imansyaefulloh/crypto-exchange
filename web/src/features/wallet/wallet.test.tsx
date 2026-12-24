import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderAt } from '../../test/render'

const ME = 'GET /api/v1/me'
const ACCOUNT = 'GET /api/v1/account'
const LEDGER = 'GET /api/v1/ledger'
const DEPOSIT = 'POST /api/v1/deposits'
const ana = { id: '1', email: 'ana@example.com', verified: true }
const DEPOSITS = 'GET /api/v1/deposits'
const empty = { available: '0.000000', in_orders: '0.000000', in_positions: '0.000000', positions: [], leverage: {} }
const noEntries = { items: [], next: null }
const entry = (id: string, amount: string) => ({ id, reason: 'deposit', amount, created_at: '2026-01-02T03:04:05Z' })

test('a deposit appears without reloading the page', async () => {
  const calls = fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [[200, empty], [200, { ...empty, available: '1500.000000' }]],
    [LEDGER]: [[200, noEntries], [200, { items: [entry('7', '1500.000000')], next: null }]],
    [DEPOSIT]: [202, { id: 'd1', status: 'pending', amount: '1500.000000', created_at: '2026-01-02T03:04:05Z' }],
  })
  renderAt('/wallet')
  expect(await screen.findByText('No activity yet.')).toBeInTheDocument()

  await userEvent.type(screen.getByLabelText('Amount in USDT'), '1500')
  await userEvent.click(screen.getByRole('button', { name: 'Deposit' }))

  expect(await screen.findByText('1,500.00 USDT', { selector: 'dd' })).toBeInTheDocument()
  expect(await within(screen.getByRole('table')).findByText('+1,500.00 USDT')).toBeInTheDocument()
  expect(calls[0]?.body).toEqual({ amount: '1500' })
  expect(calls[0]?.headers.get('Idempotency-Key')).toBeTruthy()
})

test('trying again after a failure repeats the same deposit', async () => {
  const calls = fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [200, empty],
    [LEDGER]: [200, noEntries],
    [DEPOSIT]: [
      [503, apiError('unavailable', "This isn't available right now.")],
      [202, { id: 'd1', status: 'pending', amount: '5.000000', created_at: '2026-01-02T03:04:05Z' }],
      [202, { id: 'd2', status: 'pending', amount: '5.000000', created_at: '2026-01-02T03:04:05Z' }],
    ],
  })
  renderAt('/wallet')
  const button = await screen.findByRole('button', { name: 'Deposit' })
  await userEvent.type(screen.getByLabelText('Amount in USDT'), '5')

  await userEvent.click(button)
  expect(await screen.findByRole('alert')).toHaveTextContent("This isn't available right now.")
  await userEvent.click(button)
  expect(await screen.findByRole('status')).toHaveTextContent('5.00 USDT')
  await userEvent.type(screen.getByLabelText('Amount in USDT'), '5')
  await userEvent.click(button)
  await expect.poll(() => calls.length).toBe(3)

  const keys = calls.map((call) => call.headers.get('Idempotency-Key'))
  expect(keys[1]).toBe(keys[0]) // The same deposit
  expect(keys[2]).not.toBe(keys[1]) // A new one
})

test('older entries can be loaded', async () => {
  fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [200, empty],
    [LEDGER]: [200, { items: [entry('9', '9.000000')], next: '9' }],
    [`${LEDGER}?before=9`]: [200, { items: [entry('8', '-8.000000')], next: null }],
  })
  renderAt('/wallet')

  await userEvent.click(await screen.findByRole('button', { name: 'Show older' }))

  expect(await screen.findByText('-8.00 USDT')).toBeInTheDocument()
  expect(screen.getByText('+9.00 USDT')).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Show older' })).not.toBeInTheDocument()
})

const position = {
  symbol: 'BTCUSDT-PERP',
  side: 'long',
  quantity: '0.100',
  entry_price: '60000.0',
  mark_price: '59500.0',
  margin: '600.000000',
  unrealized_pnl: '-50.000000',
  liquidation_price: '54271.3',
  leverage: 10,
  take_profit: null,
  stop_loss: null,
  closing: false,
}

test('the balance shows the total value and where the money is', async () => {
  fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [200, { ...empty, available: '1200.000000', in_orders: '200.000000', in_positions: '600.000000', positions: [position] }],
    [LEDGER]: [200, noEntries],
  })
  renderAt('/wallet')
  const balance = within(await screen.findByRole('region', { name: 'Balance' }))

  expect((await balance.findByText('Total value')).nextSibling).toHaveTextContent('1,950.00 USDT')
  expect(balance.getByText('Unrealized PnL').nextSibling).toHaveTextContent('-50.00 USDT')
  expect(balance.getByText('60%')).toBeInTheDocument()
  expect(balance.getByText('10%')).toBeInTheDocument()
  expect(balance.getByText('30%')).toBeInTheDocument()
})

test('every open position leads to its market', async () => {
  fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [200, { ...empty, in_positions: '600.000000', positions: [position] }],
    [LEDGER]: [200, noEntries],
  })
  renderAt('/wallet')
  const positions = within(await screen.findByRole('region', { name: 'Open positions' }))

  expect(positions.getByRole('link', { name: /BTCUSDT-PERP/ })).toHaveAttribute('href', '/trade/BTCUSDT-PERP')
  expect(positions.getByText('Long 10x')).toBeInTheDocument()
  expect(positions.getByText('-50.00 USDT')).toBeInTheDocument()
})

test.each(['', '0', '-5', '1,000', '10000.01', '0.0000001'])('the amount "%s" is refused without asking the exchange', async (amount) => {
  const calls = fakeApi({ [ME]: [200, ana], [ACCOUNT]: [200, empty], [LEDGER]: [200, noEntries] })
  renderAt('/wallet')
  const field = await screen.findByLabelText('Amount in USDT')
  if (amount) await userEvent.type(field, amount)
  await userEvent.click(screen.getByRole('button', { name: 'Deposit' }))

  expect(screen.getByRole('alert')).toHaveTextContent('Enter an amount from 0.000001 to 10,000 USDT.')
  expect(field).toBeInvalid()
  expect(field).toHaveFocus()
  expect(calls).toEqual([])

  await userEvent.type(field, '1')
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

const deposited = (amount: string, created_at: string, status = 'completed') => ({ id: amount, amount, status, created_at })

test('only what is left of the daily limit is offered', async () => {
  const now = new Date().toISOString()
  const calls = fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [200, empty],
    [LEDGER]: [200, noEntries],
    [DEPOSITS]: [
      200,
      {
        items: [
          deposited('46000.000000', now),
          deposited('300.000000', now, 'rejected'),
          deposited('9000.000000', '2026-01-02T03:04:05Z'),
        ],
        next: null,
      },
    ],
    [DEPOSIT]: [202, { id: 'd1', status: 'pending', amount: '4000.000000', created_at: now }],
  })
  renderAt('/wallet')

  expect(await screen.findByText('4,000.00 of 50,000 USDT left today')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: '1,000' })).toBeEnabled()
  expect(screen.getByRole('button', { name: '5,000' })).toBeDisabled()
  await userEvent.click(screen.getByRole('button', { name: 'Max' }))
  expect(screen.getByLabelText('Amount in USDT')).toHaveValue('4000')
  await userEvent.click(screen.getByRole('button', { name: 'Deposit' }))
  await expect.poll(() => calls[0]?.body).toEqual({ amount: '4000' })
})

test('without a complete list of today, no number is promised', async () => {
  const now = new Date().toISOString()
  fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [200, empty],
    [LEDGER]: [200, noEntries],
    [DEPOSITS]: [200, { items: [deposited('1.000000', now)], next: '1.000000' }],
  })
  renderAt('/wallet')
  expect(await screen.findByText('Up to 50,000 USDT per day')).toBeInTheDocument()
  await screen.findByText('No activity yet.')
  expect(screen.queryByText(/left today/)).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Max' }))
  expect(screen.getByLabelText('Amount in USDT')).toHaveValue('10000')
})

test('the history is divided into days', async () => {
  const today = { ...entry('9', '9.000000'), created_at: new Date().toISOString() }
  fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [200, empty],
    [LEDGER]: [200, { items: [today, entry('8', '8.000000'), entry('7', '7.000000')], next: null }],
  })
  renderAt('/wallet')

  expect(await screen.findByRole('rowheader', { name: 'Today' })).toBeInTheDocument()
  expect(screen.getAllByRole('rowheader')).toHaveLength(2)
})

test('after a failure, the balance can be loaded again', async () => {
  fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [[503, apiError('unavailable', "This isn't available right now.")], [200, { ...empty, available: '7.000000' }]],
    [LEDGER]: [200, noEntries],
  })
  renderAt('/wallet')
  const balance = within(await screen.findByRole('region', { name: 'Balance' }))

  expect(await balance.findByRole('alert')).toHaveTextContent("This isn't available right now.")
  await userEvent.click(balance.getByRole('button', { name: 'Try again' }))

  expect(await balance.findByText('7.00 USDT', { selector: 'dd' })).toBeInTheDocument()
  expect(balance.queryByRole('alert')).not.toBeInTheDocument()
})
