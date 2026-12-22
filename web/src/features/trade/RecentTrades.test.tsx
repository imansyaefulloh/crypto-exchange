import { render, screen } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import type { Market } from './api'
import { RecentTrades } from './RecentTrades'

vi.mock('./api', () => ({
  useTrades: () => [
    { id: '2', side: 'sell', price: '99.0', quantity: '1', time: '2026-01-01T00:00:01Z' },
    { id: '1', side: 'buy', price: '100.0', quantity: '1', time: '2026-01-01T00:00:00Z' },
  ],
}))

test('shows the side without relying on color', () => {
  render(<RecentTrades market={{ symbol: 'BTC', price_decimals: 1, quantity_decimals: 3 } as Market} />)

  const [, sold, bought] = screen.getAllByRole('row')
  expect(sold).toHaveTextContent('▼ 99.0 sold')
  expect(bought).toHaveTextContent('▲ 100.0 bought')
})
