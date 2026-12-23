import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { Market } from './api'
import { countdown, percent } from './funding'
import { MarketHeader } from './MarketHeader'

const market: Market = {
  symbol: 'BTCUSDT-PERP', price_decimals: 1, quantity_decimals: 3, max_quantity: '10.000', max_leverage: 50, default_leverage: 10,
  maintenance_rate: '0.005000', maker_fee: '0.000200', taker_fee: '0.000500', index_price: '60000.0', mark_price: '60001.0', last_price: null,
  funding_rate: '0.000100', next_funding_at: '2026-01-01T08:00:00Z',
}

beforeEach(() => {
  vi.useFakeTimers({ now: new Date('2026-01-01T06:58:57Z') })
})
afterEach(() => {
  vi.useRealTimers()
})

test('the countdown runs until the settlement', () => {
  const { rerender } = render(<MarketHeader market={market} />)
  expect(screen.getByText('1:01:03')).toBeInTheDocument()
  act(() => {
    vi.advanceTimersByTime(4000)
  })
  expect(screen.getByText('1:00:59')).toBeInTheDocument()
  // The engine's own time counts, also when it changes.
  rerender(<MarketHeader market={{ ...market, next_funding_at: '2026-01-01T07:00:00Z' }} />)
  expect(screen.getByText('0:00:59')).toBeInTheDocument()
})

test.each([
  ['0.000100', '0.0100%', 'Longs pay shorts'],
  ['-0.005000', '-0.5000%', 'Shorts pay longs'],
  ['0.000000', '0.0000%', 'Nobody pays'],
])('a rate of %s means that %s', (rate, shown, who) => {
  render(<MarketHeader market={{ ...market, funding_rate: rate }} />)
  expect(screen.getByText(shown)).toBeInTheDocument()
  expect(screen.getByText(who)).toBeInTheDocument()
})

test.each([
  ['0.000100', 'a long position worth 1,000 USDT pays about 0.10 USDT'],
  ['-0.005000', 'a short position worth 1,000 USDT pays about 5.00 USDT'],
  ['0.000000', 'nobody pays anything'],
])('a popup explains what a rate of %s costs', (rate, example) => {
  render(<MarketHeader market={{ ...market, funding_rate: rate }} />)
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'What is funding?' }))
  const popup = within(screen.getByRole('dialog', { name: 'What is funding?' }))
  expect(popup.getByText(/^At this rate/)).toHaveTextContent(example)
  expect(popup.getByText('1:01:03')).toBeInTheDocument()

  fireEvent.click(popup.getByRole('button', { name: 'Got it' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('no settlement is planned', () => {
  render(<MarketHeader market={{ ...market, next_funding_at: null }} />)
  expect(screen.queryByText(/:/)).not.toBeInTheDocument()
})

test('percent keeps every digit, and a late countdown stays at zero', () => {
  expect(percent('-0.000001')).toBe('-0.0001%')
  expect(percent('0.012345')).toBe('1.2345%')
  expect(countdown(-5000)).toBe('0:00:00')
  expect(countdown(8 * 3600_000)).toBe('8:00:00')
})
