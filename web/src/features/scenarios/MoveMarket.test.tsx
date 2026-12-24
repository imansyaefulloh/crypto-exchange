import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderWithProviders } from '../../test/render'
import { MoveMarket } from './MoveMarket'

const ME = 'GET /api/v1/me'
const STATUS = 'GET /api/v1/scenarios'
const START = 'POST /api/v1/scenarios'
const ana = { id: 'u1', email: 'ana@example.com', verified: true, admin: false }
const pumping = { running: { scenario: 'pump', elapsed_seconds: 15, total_seconds: 60 } }

const open = async () => {
  await userEvent.click(await screen.findByRole('button', { name: 'Move the market' }))
  return within(screen.getByRole('dialog', { name: 'Move the market' }))
}

test.each([
  ['Pump', 'pump'],
  ['Dump', 'crash'],
  ['Sideways', 'calm'],
])('every user can start a %s, and then sees how long it takes', async (name, scenario) => {
  const running = { running: { scenario, elapsed_seconds: 15, total_seconds: 60 } }
  const calls = fakeApi({
    [ME]: [200, ana],
    [STATUS]: [200, { toJSON: () => (calls.length > 0 ? running : { running: null }) }],
    [START]: [202, { status: 'started' }],
  })
  renderWithProviders(<MoveMarket />)
  const popup = await open()
  expect(popup.getByText(/can liquidate positions, also yours/)).toBeInTheDocument()
  await userEvent.click(popup.getByRole('button', { name: new RegExp(`^${name}`) }))
  expect(calls[0]?.body).toEqual({ scenario })
  // The popup makes room for the chart.
  expect(await screen.findByRole('button', { name: `${name} 0:45` })).toBeInTheDocument()
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('while one is running, nobody can start another', async () => {
  fakeApi({ [ME]: [200, ana], [STATUS]: [200, pumping] })
  renderWithProviders(<MoveMarket />)
  await userEvent.click(await screen.findByRole('button', { name: 'Pump 0:45' }))
  const popup = within(screen.getByRole('dialog'))
  expect(popup.getByRole('progressbar', { name: 'Pump' })).toHaveAttribute('value', '15')
  for (const name of [/^Pump/, /^Dump/, /^Sideways/]) expect(popup.getByRole('button', { name })).toBeDisabled()
})

test('a refusal is explained, and the popup stays', async () => {
  fakeApi({
    [ME]: [200, ana],
    [STATUS]: [200, { running: null }],
    [START]: [409, apiError('price_too_far', 'The price is already far from normal.')],
  })
  renderWithProviders(<MoveMarket />)
  const popup = await open()
  await userEvent.click(popup.getByRole('button', { name: /^Pump/ }))
  expect(await popup.findByRole('alert')).toHaveTextContent('The price is already far from normal.')
})

test('a visitor is asked to log in', async () => {
  fakeApi({ [ME]: [401, apiError('not_logged_in', 'Log in to continue.')] })
  renderWithProviders(<MoveMarket />)
  const popup = await open()
  expect(popup.getByRole('link', { name: 'Log in' })).toHaveAttribute('href', '/login')
  expect(popup.queryByRole('button', { name: /^Pump/ })).not.toBeInTheDocument()
})
