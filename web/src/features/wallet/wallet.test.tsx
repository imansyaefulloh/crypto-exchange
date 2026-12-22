import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderAt } from '../../test/render'

const ME = 'GET /api/v1/me'
const ACCOUNT = 'GET /api/v1/account'
const LEDGER = 'GET /api/v1/ledger'
const DEPOSIT = 'POST /api/v1/deposits'
const ana = { id: '1', email: 'ana@example.com', verified: true }
const empty = { available: '0.000000', in_orders: '0.000000' }
const noEntries = { items: [], next: null }
const entry = (id: string, amount: string) => ({ id, reason: 'deposit', amount, created_at: '2026-01-02T03:04:05Z' })

test('a deposit appears without reloading the page', async () => {
  const calls = fakeApi({
    [ME]: [200, ana],
    [ACCOUNT]: [[200, empty], [200, { available: '1500.000000', in_orders: '0.000000' }]],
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
