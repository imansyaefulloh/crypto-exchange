import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'
import { fakeApi } from '../../test/render'
import type { Market } from './api'
import { OrderBook } from './OrderBook'

const market = { symbol: 'BTCUSDT-PERP', price_decimals: 1, quantity_decimals: 3, mark_price: '60000.0' } as Market

test('the keyboard stays in its row when the prices change', async () => {
  fakeApi({
    'GET /api/v1/markets/BTCUSDT-PERP/book': [200, { asks: [['60001.0', '1.000'], ['60002.0', '1.000']], bids: [['59999.0', '1.000'], ['59998.0', '1.000']] }],
    'GET /api/v1/markets/BTCUSDT-PERP/trades': [200, []],
  })
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const pick = vi.fn()
  render(
    <QueryClientProvider client={client}>
      <OrderBook market={market} onPick={pick} />
    </QueryClientProvider>,
  )
  const row = await screen.findByRole('button', { name: /^Buy orders at 59998/ })
  row.focus()
  const book = client.getQueryCache().getAll().find((q) => q.queryKey.includes('book'))
  act(() => {
    client.setQueryData(book?.queryKey ?? [], (old: object) => ({ ...old, asks: [['60011.0', '1.000'], ['60012.0', '1.000']], bids: [['60009.0', '1.000'], ['60008.0', '1.000']] }))
  })
  expect(await screen.findByRole('button', { name: /^Buy orders at 60008/ })).toHaveFocus()
  // It picks the price that is there now.
  await userEvent.keyboard('{Enter}')
  expect(pick).toHaveBeenCalledWith('60008.0')
})
