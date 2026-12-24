import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderAt } from '../../test/render'

const REGISTER = 'POST /api/v1/auth/register'
const VERIFY = 'POST /api/v1/auth/email/verify'
const RESEND = 'POST /api/v1/auth/email/resend'

async function fillAndSubmit(email: string, password: string) {
  await userEvent.type(screen.getByLabelText('Email'), email)
  // Enter submits the form, so it works without a mouse.
  await userEvent.type(screen.getByLabelText('Password'), `${password}{Enter}`)
}

test('registering asks the visitor to check their email', async () => {
  const calls = fakeApi({ [REGISTER]: [202, { status: 'check_email' }] })
  renderAt('/register')

  await fillAndSubmit('ana@example.com', 'a long password')

  expect(await screen.findByRole('heading', { name: 'Check your email' })).toBeInTheDocument()
  expect(calls[0]?.body).toEqual({ email: 'ana@example.com', password: 'a long password' })
  // Registering again wouldn't send another one.
  expect(screen.getByRole('link', { name: 'Request a new link' })).toHaveAttribute('href', '/verify-email')
})

test('a short password is caught before anything is sent', async () => {
  const calls = fakeApi({})
  renderAt('/register')

  await fillAndSubmit('ana@example.com', 'short')

  expect(screen.getByRole('alert')).toHaveTextContent('at least 10 characters')
  expect(calls).toHaveLength(0)
})

test('an error from the API is shown, and the email is kept', async () => {
  fakeApi({ [REGISTER]: [422, apiError('invalid_email', 'Enter a valid email address.')] })
  renderAt('/register')

  await fillAndSubmit('ana@example', 'a long password')

  expect(await screen.findByRole('alert')).toHaveTextContent('Enter a valid email address.')
  expect(screen.getByLabelText('Email')).toHaveValue('ana@example')
})

test('a lost connection gives a helpful message', async () => {
  fakeApi({})
  renderAt('/register')

  await fillAndSubmit('ana@example.com', 'a long password')

  expect(await screen.findByRole('alert')).toHaveTextContent('Check your connection')
})

test('the email link verifies the account after a click', async () => {
  const calls = fakeApi({ [VERIFY]: [200, { status: 'verified' }] })
  renderAt('/verify-email#token=SECRET')

  expect(screen.getByRole('main')).toHaveTextContent('Then you can deposit play money and start trading.')
  // Some mail programs open links by themselves, so opening isn't enough.
  expect(calls).toHaveLength(0)
  await userEvent.click(screen.getByRole('button', { name: 'Verify my email' }))

  expect(await screen.findByRole('heading', { name: 'Your email is verified' })).toBeInTheDocument()
  expect(within(screen.getByRole('main')).getByRole('link', { name: 'Log in' })).toHaveAttribute('href', '/login')
  expect(calls[0]?.body).toEqual({ token: 'SECRET' })
})

test('an expired link offers a new one', async () => {
  const calls = fakeApi({
    [VERIFY]: [422, apiError('invalid_link', 'This link is no longer valid. Request a new one.')],
    [RESEND]: [202, { status: 'check_email' }],
  })
  renderAt('/verify-email#token=OLD')
  await userEvent.click(screen.getByRole('button', { name: 'Verify my email' }))
  expect(await screen.findByRole('alert')).toHaveTextContent('no longer valid')

  await userEvent.type(screen.getByLabelText('Email'), 'ana@example.com')
  await userEvent.click(screen.getByRole('button', { name: 'Send a new link' }))

  expect(await screen.findByRole('heading', { name: 'Check your email' })).toBeInTheDocument()
  expect(screen.getByRole('main')).toHaveTextContent('If ana@example.com still needs to be verified, we have sent a new link to it.')
  expect(screen.getByRole('button', { name: 'Use a different email' })).toBeInTheDocument()
  expect(calls.at(-1)?.body).toEqual({ email: 'ana@example.com' })
})

test('a link without a token goes straight to requesting a new one', () => {
  fakeApi({})
  renderAt('/verify-email')
  expect(screen.getByRole('button', { name: 'Send a new link' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Verify my email' })).not.toBeInTheDocument()
})
