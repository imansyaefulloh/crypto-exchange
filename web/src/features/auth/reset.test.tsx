import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderAt } from '../../test/render'

const RESET = 'POST /api/v1/auth/password/reset'

test('asking for a reset gives the same answer for every address', async () => {
  const calls = fakeApi({ 'POST /api/v1/auth/password/forgot': [202, { status: 'check_email' }] })
  renderAt('/login')

  await userEvent.click(await screen.findByRole('link', { name: 'Forgot your password?' }))
  await userEvent.type(screen.getByLabelText('Email'), 'ana@example.com{Enter}')

  expect(await screen.findByText(/If ana@example.com has an account/)).toBeInTheDocument()
  expect(calls[0]?.body).toEqual({ email: 'ana@example.com' })
})

test('the email link sets a new password', async () => {
  const calls = fakeApi({ [RESET]: [200, { status: 'password_changed' }] })
  renderAt('/reset-password#token=SECRET')

  await userEvent.type(screen.getByLabelText('New password'), 'short{Enter}')
  expect(screen.getByRole('alert')).toHaveTextContent('at least 10 characters')
  expect(calls).toHaveLength(0)

  await userEvent.type(screen.getByLabelText('New password'), ' but now long enough{Enter}')
  expect(await screen.findByRole('heading', { name: 'Password changed' })).toBeInTheDocument()
  expect(calls[0]?.body).toEqual({ token: 'SECRET', password: 'short but now long enough' })
})

test('a used link leads to a new request', async () => {
  fakeApi({ [RESET]: [422, apiError('invalid_link', 'This link is no longer valid. Request a new one.')] })
  renderAt('/reset-password#token=OLD')

  await userEvent.type(screen.getByLabelText('New password'), 'a long password{Enter}')

  expect(await screen.findByRole('alert')).toHaveTextContent('no longer valid')
  expect(screen.getByRole('link', { name: 'Request a new link' })).toHaveAttribute('href', '/forgot-password')
})
