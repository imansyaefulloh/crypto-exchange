import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'
import { apiError, fakeApi, renderAt } from '../../test/render'

vi.mock('./Chart', () => ({ default: () => null }))

const market = {
  symbol: 'BTCUSDT-PERP', price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maintenance_rate: '0.005000', maker_fee: '0.000200', taker_fee: '0.000500', index_price: '60000.0', mark_price: '60000.0', last_price: null, funding_rate: '0.000100', next_funding_at: null,
}
const position = {
  symbol: 'BTCUSDT-PERP', side: 'long', quantity: '0.100', entry_price: '60000.0', mark_price: '60000.0', margin: '600.000000',
  unrealized_pnl: '0.000000', liquidation_price: '54271.3', leverage: 10, take_profit: null, stop_loss: null, closing: false,
}
const account = (...positions: unknown[]) => ({ available: '1000.000000', in_orders: '0.000000', in_positions: '0.000000', positions, leverage: {} })
const PLACE = 'POST /api/v1/orders'
const SET = 'PUT /api/v1/positions/BTCUSDT-PERP/triggers'
const base = {
  'GET /api/v1/me': [200, { id: '1', email: 'ana@example.com', verified: true }] as [number, unknown],
  'GET /api/v1/account': [200, account()] as [number, unknown],
  'GET /api/v1/markets': [200, [market]] as [number, unknown],
  'GET /api/v1/markets/BTCUSDT-PERP/book': [200, { bids: [], asks: [] }] as [number, unknown],
  'GET /api/v1/markets/BTCUSDT-PERP/trades': [200, []] as [number, unknown],
  'GET /api/v1/orders?state=open&symbol=BTCUSDT-PERP': [200, { items: [], next: null }] as [number, unknown],
  'GET /api/v1/orders?symbol=BTCUSDT-PERP': [200, { items: [], next: null }] as [number, unknown],
}

type Form = ReturnType<typeof within>
const buySide = async (): Promise<Form> => within(await screen.findByRole('group', { name: 'Buy order' }))

async function setPrice(form: Form, price: string) {
  await userEvent.clear(form.getByLabelText('Price in USDT'))
  await userEvent.type(form.getByLabelText('Price in USDT'), price)
}

test('an order shows what both prices would mean, and sends them', async () => {
  const calls = fakeApi({ ...base, [PLACE]: [202, { id: 'o1', status: 'pending' }] })
  renderAt('/trade/BTCUSDT-PERP')
  const form = await buySide()
  await setPrice(form, '59000')
  await userEvent.type(form.getByLabelText('Size in BTC'), '0.1')
  await userEvent.click(form.getByLabelText('TP/SL'))
  await userEvent.type(form.getByLabelText('Take-profit price'), '61000')
  await userEvent.type(form.getByLabelText('Stop-loss price'), '58000')

  const buy = form.getByLabelText('Cost of Buy / Long')
  expect(buy).toHaveTextContent('At take-profit+200.00 USDT')
  expect(buy).toHaveTextContent('At stop-loss-100.00 USDT')
  // The same prices make no sense for a short position.
  const sell = within(screen.getByRole('group', { name: 'Sell order' }))
  await setPrice(sell, '59000')
  await userEvent.type(sell.getByLabelText('Size in BTC'), '0.1')
  await userEvent.click(sell.getByLabelText('TP/SL'))
  await userEvent.type(sell.getByLabelText('Take-profit price'), '61000')
  expect(sell.getByRole('button', { name: 'Sell / Short' })).toBeDisabled()
  expect(sell.getByLabelText('Cost of Sell / Short')).toHaveTextContent('These prices are on the wrong side for a short position.')

  await userEvent.click(form.getByRole('button', { name: 'Buy / Long' }))
  await waitFor(() => {
    expect(calls[0]?.body).toMatchObject({ side: 'buy', take_profit: '61000', stop_loss: '58000' })
  })
  expect(form.getByLabelText('Stop-loss price')).toHaveValue('')
})

test('the form warns about a stop-loss that can never trigger', async () => {
  fakeApi(base)
  renderAt('/trade/BTCUSDT-PERP')
  const form = await buySide()
  await setPrice(form, '60000')
  await userEvent.type(form.getByLabelText('Size in BTC'), '0.1')
  await userEvent.click(form.getByLabelText('TP/SL'))
  // A 10x long position is liquidated at 60,000 × 0.9 / 0.995 = 54,271.3.
  await userEvent.type(form.getByLabelText('Stop-loss price'), '54271.4')
  expect(form.queryByText(/never trigger/)).not.toBeInTheDocument()
  await userEvent.clear(form.getByLabelText('Stop-loss price'))
  await userEvent.type(form.getByLabelText('Stop-loss price'), '54271.3')
  expect(form.getByText(/liquidated at about 54,271.3, so this stop-loss would never trigger/)).toBeInTheDocument()
})

test('reduce-only orders have no triggers', async () => {
  const calls = fakeApi({ ...base, [PLACE]: [202, { id: 'o1', status: 'pending' }] })
  renderAt('/trade/BTCUSDT-PERP')
  const form = await buySide()
  await setPrice(form, '60000')
  await userEvent.type(form.getByLabelText('Size in BTC'), '0.1')
  await userEvent.click(form.getByLabelText('TP/SL'))
  await userEvent.type(form.getByLabelText('Stop-loss price'), '59000')
  await userEvent.click(screen.getByLabelText('Reduce-only'))
  expect(form.queryByLabelText('Stop-loss price')).not.toBeInTheDocument()
  expect(form.getByLabelText('TP/SL')).toBeDisabled()
  await userEvent.click(form.getByRole('button', { name: 'Buy / Long' }))
  await waitFor(() => {
    expect(calls).toHaveLength(1)
  })
  expect(calls[0]?.body).not.toHaveProperty('stop_loss')
})

test('triggers of a position can be set and removed', async () => {
  const calls = fakeApi({
    ...base,
    'GET /api/v1/account': [[200, account(position)], [200, account({ ...position, take_profit: '65000.0', stop_loss: '58000.0' })], [200, account(position)]],
    [SET]: [202, { status: 'pending' }],
    'DELETE /api/v1/positions/BTCUSDT-PERP/triggers': [202, { status: 'pending' }],
  })
  renderAt('/trade/BTCUSDT-PERP')
  const panel = within(await screen.findByRole('region', { name: 'Positions' }))
  await userEvent.click(await panel.findByRole('button', { name: 'Set take-profit and stop-loss for BTCUSDT-PERP' }))
  await userEvent.type(panel.getByLabelText('Take-profit price'), '65000')
  await userEvent.type(panel.getByLabelText('Stop-loss price'), '58000')
  expect(panel.getByText('+500.00 USDT')).toBeInTheDocument()
  expect(panel.getByText('-200.00 USDT')).toBeInTheDocument()
  await userEvent.click(panel.getByRole('button', { name: 'Save' }))
  expect(calls[0]?.body).toEqual({ take_profit: '65000', stop_loss: '58000' })
  expect(await panel.findByText('65,000.0 / 58,000.0')).toBeInTheDocument()

  await userEvent.click(panel.getByRole('button', { name: /^Set take-profit/ }))
  expect(panel.getByLabelText('Stop-loss price')).toHaveValue('58000.0')
  await userEvent.click(panel.getByRole('button', { name: 'Remove both' }))
  expect(calls[1]?.route).toBe('DELETE /api/v1/positions/BTCUSDT-PERP/triggers')
})

test('a refused trigger keeps the form open and says why', async () => {
  fakeApi({ ...base, 'GET /api/v1/account': [200, account(position)], [SET]: [422, apiError('invalid_trigger', 'Wrong side.')] })
  renderAt('/trade/BTCUSDT-PERP')
  const panel = within(await screen.findByRole('region', { name: 'Positions' }))
  await userEvent.click(await panel.findByRole('button', { name: /^Set take-profit/ }))
  await userEvent.type(panel.getByLabelText('Stop-loss price'), '54000')
  expect(panel.getByText(/would never trigger/)).toBeInTheDocument()
  await userEvent.click(panel.getByRole('button', { name: 'Save' }))
  expect(await panel.findByRole('alert')).toHaveTextContent('Wrong side.')
  expect(panel.getByLabelText('Stop-loss price')).toHaveValue('54000')
})

test('a position that is closing offers nothing to click', async () => {
  fakeApi({ ...base, 'GET /api/v1/account': [200, account({ ...position, closing: true })] })
  renderAt('/trade/BTCUSDT-PERP')
  const panel = within(await screen.findByRole('region', { name: 'Positions' }))
  expect(await panel.findByText('Closing…')).toBeInTheDocument()
  expect(panel.queryByRole('button')).not.toBeInTheDocument()
})

test('history says what happened to each trigger', async () => {
  const trigger = {
    id: 't1', symbol: 'BTCUSDT-PERP', kind: 'stop_loss', price: '58000.0', status: 'triggered', reason: '',
    created_at: '2026-01-02T03:04:05Z', updated_at: '2026-01-02T04:04:05Z',
  }
  const other = { ...trigger, id: 't2', kind: 'take_profit', price: '65000.0', status: 'cancelled', reason: 'other_triggered' }
  fakeApi({ ...base, 'GET /api/v1/triggers': [200, { items: [trigger, other], next: null }] })
  renderAt('/history/triggers')
  expect(await screen.findByText('Stop-loss')).toBeInTheDocument()
  expect(screen.getByText('Triggered')).toBeInTheDocument()
  expect(screen.getByText('The other trigger closed the position.')).toBeInTheDocument()
})
