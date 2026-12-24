import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderAt } from '../../test/render'

const RESET = 'POST /api/v1/auth/password/reset'

test('asking for a reset gives the same answer for every address', async () => {
  const calls = fakeApi({ 'POST /api/v1/auth/password/forgot': [202, { status: 'check_email' }] })
  renderAt('/login')

  await userEvent.click(await screen.findByRole('link', { name: 'Forgot your password?' }))
  await userEvent.type(screen.getByLabelText('Email'), 'ana@example.com{Enter}')

  expect(await screen.findByRole('heading', { name: 'Check your email' })).toBeInTheDocument()
  expect(screen.getByRole('main')).toHaveTextContent('If ana@example.com has an account, we have sent a link to it. It works for 30 minutes.')
  expect(calls[0]?.body).toEqual({ email: 'ana@example.com' })
})

/** Fills in both fields and presses Enter. */
async function choose(password: string, again = password) {
  for (const [label, text] of [['New password', password], ['Confirm new password', again]] as const) {
    await userEvent.clear(screen.getByLabelText(label))
    await userEvent.type(screen.getByLabelText(label), text)
  }
  await userEvent.keyboard('{Enter}')
}

test('the email link sets a new password', async () => {
  const calls = fakeApi({ [RESET]: [200, { status: 'password_changed' }] })
  renderAt('/reset-password#token=SECRET')

  await choose('short')
  expect(screen.getByRole('alert')).toHaveTextContent('at least 10 characters')
  expect(calls).toHaveLength(0)

  await choose('a long password')
  expect(await screen.findByRole('heading', { name: 'Password changed' })).toBeInTheDocument()
  expect(within(screen.getByRole('main')).getByRole('link', { name: 'Log in' })).toHaveAttribute('href', '/login')
  expect(calls[0]?.body).toEqual({ token: 'SECRET', password: 'a long password' })
})

test.each([['a typing mistake', 'a long pasword'], ['nothing', '']])('a new password is not saved when it is confirmed with %s', async (_, again) => {
  const calls = fakeApi({ [RESET]: [200, { status: 'password_changed' }] })
  renderAt('/reset-password#token=SECRET')

  await userEvent.type(screen.getByLabelText('New password'), 'a long password')
  await userEvent.type(screen.getByLabelText('Confirm new password'), `${again}{Enter}`)

  expect(screen.getByRole('alert')).toHaveTextContent('The two passwords are not the same.')
  expect(calls).toHaveLength(0)
})

test('a used link leads to a new request', async () => {
  fakeApi({ [RESET]: [422, apiError('invalid_link', 'This link is no longer valid. Request a new one.')] })
  renderAt('/reset-password#token=OLD')

  await choose('a long password')

  expect(await screen.findByRole('alert')).toHaveTextContent('no longer valid')
  expect(screen.getByRole('link', { name: 'Request a new link' })).toHaveAttribute('href', '/forgot-password')
})

test('a wrong address can be corrected after asking for a reset', async () => {
  fakeApi({ 'POST /api/v1/auth/password/forgot': [202, { status: 'check_email' }] })
  renderAt('/forgot-password')
  await userEvent.type(screen.getByLabelText('Email'), 'ana@exmaple.com{Enter}')

  await userEvent.click(await screen.findByRole('button', { name: 'Use a different email' }))

  expect(screen.getByLabelText('Email')).toHaveValue('ana@exmaple.com')
  expect(screen.getByRole('link', { name: 'Back to log in' })).toHaveAttribute('href', '/login')
})

test('a link without a token explains what to do', () => {
  fakeApi({})
  renderAt('/reset-password')
  expect(screen.getByRole('heading', { name: 'This link is incomplete' })).toBeInTheDocument()
  expect(screen.getByRole('main')).toHaveTextContent('Copy the whole address from the email')
  expect(screen.getByRole('link', { name: 'Request a new link' })).toHaveAttribute('href', '/forgot-password')
})
