import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test, vi } from 'vitest'
import { fakeApi } from '../../test/render'
import { ChartPanel } from './ChartPanel'
import type { Market } from './api'

vi.mock('./Chart', () => ({ default: ({ interval }: { interval: string }) => <p>{`chart of ${interval}`}</p> }))

beforeEach(() => { fakeApi({}) })

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ChartPanel market={{ symbol: 'BTC' } as Market} onPlaced={() => undefined} />
    </QueryClientProvider>,
  )
const bar = () => within(screen.getByRole('group', { name: 'Timeframe' })).getAllByRole('button').map((b) => b.textContent)
const popup = () => within(screen.getByRole('dialog', { name: 'Timeframes' }))
const names = (group: string) => within(popup().getByRole('group', { name: group })).queryAllByRole('button').map((b) => b.textContent)
const open = () => userEvent.click(screen.getByRole('button', { name: /more timeframes/i }))

test('the arrow opens a popup with the pinned and the other timeframes', async () => {
  show()
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  await open()
  expect(names('Pinned')).toEqual(['1m', '5m', '15m', '1H', '4H', '1D'])
  expect(names('Available')).toEqual(['3m', '30m', '2H', '6H', '8H', '12H', '1W'])
})

test('a timeframe that is not pinned appears on the arrow button', async () => {
  show()
  await open()
  await userEvent.click(popup().getByRole('button', { name: '2H' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(await screen.findByText('chart of 2h')).toBeInTheDocument()
  const arrow = screen.getByRole('button', { name: '2H, more timeframes' })
  expect(arrow).toHaveFocus()
  await userEvent.click(screen.getByRole('button', { name: '5m' }))
  expect(screen.getByRole('button', { name: 'More timeframes' })).toBeInTheDocument()
})

test('editing pins and unpins, and only saving changes the bar', async () => {
  const { unmount } = show()
  await open()
  await userEvent.click(popup().getByRole('button', { name: 'Edit' }))
  await userEvent.click(popup().getByRole('button', { name: 'Unpin 5m' }))
  // The same button moves to the other group, and a keyboard user moves with it.
  expect(popup().getByRole('button', { name: 'Pin 5m' })).toHaveFocus()
  await userEvent.click(popup().getByRole('button', { name: 'Pin 3m' }))
  expect(names('Pinned')).toEqual(['1m', '3m', '15m', '1H', '4H', '1D'])
  expect(bar()).toContain('5m')
  await userEvent.click(popup().getByRole('button', { name: 'Save' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(bar().slice(0, 6)).toEqual(['1m', '3m', '15m', '1H', '4H', '1D'])

  // The browser remembers the bar and the chosen timeframe.
  await userEvent.click(screen.getByRole('button', { name: '3m' }))
  unmount()
  show()
  expect(await screen.findByText('chart of 3m')).toBeInTheDocument()
  expect(bar().slice(0, 6)).toEqual(['1m', '3m', '15m', '1H', '4H', '1D'])
})

test.each([
  ['Escape', () => userEvent.keyboard('{Escape}')],
  ['a click outside', () => userEvent.click(document.body)],
  ['the arrow', open],
])('%s closes the popup without saving', async (_, close) => {
  show()
  await open()
  await userEvent.click(popup().getByRole('button', { name: 'Edit' }))
  await userEvent.click(popup().getByRole('button', { name: 'Unpin 1m' }))
  await close()
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(bar()).toContain('1m')
  await open()
  expect(names('Pinned')).toContain('1m')
  expect(popup().getByRole('button', { name: 'Edit' })).toBeInTheDocument()
})

test('everything can be unpinned, and broken memories are ignored', async () => {
  localStorage.setItem('timeframe', '7y')
  localStorage.setItem('timeframes', '7y,1h,,1h')
  show()
  expect(await screen.findByText('chart of 1m')).toBeInTheDocument()
  await open()
  expect(names('Pinned')).toEqual(['1H'])
  await userEvent.click(popup().getByRole('button', { name: 'Edit' }))
  await userEvent.click(popup().getByRole('button', { name: 'Unpin 1H' }))
  await userEvent.click(popup().getByRole('button', { name: 'Save' }))
  expect(bar()).toEqual(['1m'])
})

const addCustom = async (count: string, type?: string) => {
  await open()
  await userEvent.click(popup().getByRole('button', { name: 'Add a custom interval' }))
  const dialog = within(screen.getByRole('dialog', { name: 'Add custom interval' }))
  if (type) await userEvent.selectOptions(dialog.getByLabelText('Type'), type)
  await userEvent.type(dialog.getByLabelText('Interval'), count)
  return dialog
}

test('a custom interval is shown at once, and can be pinned', async () => {
  const { unmount } = show()
  const dialog = await addCustom('7')
  await userEvent.click(dialog.getByRole('button', { name: 'Add' }))
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(await screen.findByText('chart of 7m')).toBeInTheDocument()
  await open()
  expect(names('Custom intervals')).toEqual(['7m', '+'])
  await userEvent.click(popup().getByRole('button', { name: 'Edit' }))
  await userEvent.click(popup().getByRole('button', { name: 'Pin 7m' }))
  await userEvent.click(popup().getByRole('button', { name: 'Save' }))
  expect(bar().slice(0, 4)).toEqual(['1m', '5m', '7m', '15m'])
  unmount()
  show()
  expect(await screen.findByText('chart of 7m')).toBeInTheDocument()
  expect(bar().slice(0, 4)).toEqual(['1m', '5m', '7m', '15m'])
})

test('a custom interval can be deleted, also when it is pinned', async () => {
  localStorage.setItem('customTimeframes', '7m,1M,5m,9y')
  localStorage.setItem('timeframes', '1m,7m')
  show()
  await open()
  expect(names('Pinned')).toEqual(['1m', '7m'])
  expect(names('Custom intervals')).toEqual(['1M', '+'])
  await userEvent.click(popup().getByRole('button', { name: 'Delete custom intervals' }))
  expect(popup().queryByRole('button', { name: 'Delete 1m' })).not.toBeInTheDocument()
  await userEvent.click(popup().getByRole('button', { name: 'Delete 7m' }))
  expect(names('Pinned')).toEqual(['1m'])
  await userEvent.click(popup().getByRole('button', { name: 'Delete 1M' }))
  expect(names('Custom intervals')).toEqual(['+'])
  expect(popup().getByRole('button', { name: 'Add a custom interval' })).toHaveFocus()
  expect(popup().queryByRole('button', { name: 'Delete custom intervals' })).not.toBeInTheDocument()
  expect(localStorage.getItem('timeframes')).toBe('1m')
})

test.each([
  ['60', undefined, 'Choose a whole number from 1 to 59.'],
  ['0', 'Hours', 'Choose a whole number from 1 to 23.'],
  ['1.5', 'Months', 'Choose a whole number from 1 to 12.'],
  ['5', undefined, 'You already have 5m. Choose another one.'],
  ['7', 'Days', 'You already have 1W. Choose another one.'],
])('%s %s is refused', async (count, type, problem) => {
  show()
  const dialog = await addCustom(count, type)
  expect(dialog.getByText(problem)).toBeInTheDocument()
  expect(dialog.getByRole('button', { name: 'Add' })).toBeDisabled()
  await userEvent.click(dialog.getByRole('button', { name: 'Cancel' }))
  expect(screen.getByRole('button', { name: 'More timeframes' })).toBeInTheDocument()
})
