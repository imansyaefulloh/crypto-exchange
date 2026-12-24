import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { expect, test } from 'vitest'
import { ChartTypes } from './ChartTypes'
import { CHART_TYPES, parseChartType, type ChartType } from './chartTypes'

function Page() {
  const [type, setType] = useState<ChartType>('candles')
  return <><ChartTypes value={type} onChange={setType} /><p>outside</p></>
}
const opener = () => screen.getByRole('button', { name: /^Chart type/ })
const items = () => within(screen.getByRole('dialog', { name: 'Chart type' })).getAllByRole('button')
const focused = () => document.activeElement?.textContent

test('the menu has all types, and marks the one in use', async () => {
  render(<Page />)
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  await userEvent.click(opener())
  expect(opener()).toHaveAttribute('aria-expanded', 'true')
  expect(items().map((i) => i.textContent)).toEqual(Object.values(CHART_TYPES))
  expect(items().filter((i) => i.ariaPressed === 'true').map((i) => i.textContent)).toEqual(['Candles'])
  expect(focused()).toBe('Candles')
})

test('choosing a type closes the menu and returns the focus', async () => {
  render(<Page />)
  await userEvent.click(opener())
  await userEvent.click(screen.getByRole('button', { name: 'Renko' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Chart type: Renko' })).toHaveFocus()
})

test('the arrow keys move around, and Escape or a click elsewhere closes', async () => {
  render(<Page />)
  await userEvent.click(opener())
  await userEvent.keyboard('{ArrowDown}')
  expect(focused()).toBe('Hollow candles')
  await userEvent.keyboard('{ArrowUp}{ArrowUp}{ArrowUp}')
  expect(focused()).toBe('Point & figure')
  await userEvent.keyboard('{ArrowDown}')
  expect(focused()).toBe('Bars')
  await userEvent.keyboard('{Escape}')
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(opener()).toHaveFocus()
  await userEvent.click(opener())
  await userEvent.click(screen.getByText('outside'))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  await userEvent.click(opener())
  await userEvent.click(opener())
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('an unknown type becomes candles', () => {
  expect([null, '', 'toString', 'pie', 'kagi'].map(parseChartType)).toEqual(['candles', 'candles', 'candles', 'candles', 'kagi'])
})
