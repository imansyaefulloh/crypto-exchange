import { render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'
import { PageTitle } from './PageTitle'

test('names the page and its browser tab', () => {
  const { rerender } = render(<PageTitle>Wallet</PageTitle>)
  expect(screen.getByRole('heading', { level: 1, name: 'Wallet' })).toBeInTheDocument()
  expect(document.title).toBe('Wallet – Crypto Exchange Simulation')

  rerender(<PageTitle tab="Fills">History</PageTitle>)
  expect(screen.getByRole('heading', { level: 1, name: 'History' })).toBeInTheDocument()
  expect(document.title).toBe('Fills – Crypto Exchange Simulation')
})
