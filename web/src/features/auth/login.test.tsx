import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderAt } from '../../test/render'

const ME = 'GET /api/v1/me'
const LOGIN = 'POST /api/v1/auth/login'
const LOGOUT = 'POST /api/v1/auth/logout'
const ana = { id: '1', email: 'ana@example.com', verified: true }
const loggedOut: [number, unknown] = [401, apiError('not_logged_in', 'Log in to continue.')]

async function logIn() {
  await userEvent.type(await screen.findByLabelText('Email'), 'ana@example.com')
  await userEvent.type(screen.getByLabelText('Password'), 'a long password{Enter}')
}

test('a private page asks for login, then opens', async () => {
  fakeApi({ [ME]: [loggedOut, [200, ana]], [LOGIN]: [200, { status: 'logged_in' }] })
  renderAt('/account')

  await logIn()

  expect(await screen.findByRole('heading', { name: 'Your account' })).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Your account' }))
  expect(screen.getByRole('navigation')).toHaveTextContent('ana@example.com')
})

test('a wrong password shows one message for both fields', async () => {
  fakeApi({ [ME]: loggedOut, [LOGIN]: [401, apiError('bad_login', 'The email or password is wrong.')] })
  renderAt('/login')

  await logIn()

  expect(await screen.findByRole('alert')).toHaveTextContent('The email or password is wrong.')
})

test('logging out returns to a public page', async () => {
  fakeApi({ [ME]: [[200, ana], loggedOut], [LOGOUT]: [204, null] })
  renderAt('/account')

  await userEvent.click(await screen.findByRole('button', { name: 'Your account' }))
  await userEvent.click(screen.getByRole('button', { name: 'Log out' }))

  expect(await screen.findByRole('link', { name: 'Log in' })).toBeInTheDocument()
  expect(screen.queryByText('ana@example.com')).not.toBeInTheDocument()
})

test('an unverified user is reminded and can get a new link', async () => {
  const calls = fakeApi({
    [ME]: [200, { ...ana, verified: false }],
    'POST /api/v1/auth/email/resend': [202, { status: 'check_email' }],
  })
  renderAt('/account')

  await userEvent.click(await screen.findByRole('button', { name: 'Send the link again' }))

  expect(await screen.findByText(/We have sent a new link/)).toBeInTheDocument()
  expect(calls.at(-1)?.body).toEqual({ email: 'ana@example.com' })
})

test('a private page does not claim that you are logged out when the API is down', async () => {
  fakeApi({ [ME]: [503, apiError('unavailable', "This isn't available right now.")] })
  renderAt('/account')

  expect(await screen.findByRole('alert')).toHaveTextContent("This isn't available right now.")
  expect(screen.queryByLabelText('Password')).not.toBeInTheDocument()
})
