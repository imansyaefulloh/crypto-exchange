import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderAt } from '../../test/render'

const ME = 'GET /api/v1/me'
const STATUS = 'GET /api/v1/admin/status'
const START = 'POST /api/v1/admin/scenarios'
const root = {
  id: 'a1',
  email: 'root@example.com',
  verified: true,
  admin: true,
}
const quiet = {
  running: null,
  bot_requests: { maker: 1200, noise: 7 },
  actions: [],
}
const crash = {
  ...quiet,
  running: { scenario: 'crash', elapsed_seconds: 15, total_seconds: 60 },
  actions: [
    {
      id: 1,
      admin_id: 'a1',
      action: 'crash',
      created_at: '2026-01-02T03:04:05Z',
    },
  ],
}

test('a crash starts only after a confirmation, and shows its progress', async () => {
  const calls = fakeApi({
    [ME]: [200, root],
    // The page asks every second, so the answer depends on the click, not on the time.
    [STATUS]: [200, { toJSON: () => (calls.length > 0 ? crash : quiet) }],
    [START]: [202, { status: 'started' }],
  })
  renderAt('/admin')
  expect(await screen.findByText('Nothing special is happening.')).toBeInTheDocument()
  expect(screen.getByText('1,200')).toBeInTheDocument()

  await userEvent.click(screen.getByRole('button', { name: 'Crash' }))
  expect(calls).toHaveLength(0)
  await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(calls).toHaveLength(0)

  await userEvent.click(screen.getByRole('button', { name: 'Crash' }))
  await userEvent.click(screen.getByRole('button', { name: 'Yes, crash the market' }))
  expect(calls[0]?.body).toEqual({ scenario: 'crash' })
  expect(await screen.findByRole('progressbar', { name: 'Crash' })).toHaveAttribute('value', '15')
  expect(screen.getByRole('button', { name: 'Pump' })).toBeDisabled()
  expect(screen.getByRole('cell', { name: 'a1' })).toBeInTheDocument()
})

test('a pump starts at once, and a refusal is explained', async () => {
  const calls = fakeApi({
    [ME]: [200, root],
    [STATUS]: [200, quiet],
    [START]: [409, apiError('scenario_running', 'Another scenario is still running. Wait until it has ended.')],
  })
  renderAt('/admin')
  await userEvent.click(await screen.findByRole('button', { name: 'Pump' }))
  expect(calls[0]?.body).toEqual({ scenario: 'pump' })
  expect(await screen.findByRole('alert')).toHaveTextContent('Another scenario is still running.')
})

test('nobody else sees the page or a link to it', async () => {
  for (const me of [
    [200, { ...root, admin: false }],
    [401, apiError('not_logged_in', 'Log in to continue.')],
  ] as [number, unknown][]) {
    fakeApi({ [ME]: me })
    const { unmount } = renderAt('/admin')
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Admin' })).not.toBeInTheDocument()
    unmount()
  }
})
