import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test } from 'vitest'
import { apiError, fakeApi, renderAt } from './test/render'

const ME = 'GET /api/v1/me'
const LOGOUT = 'POST /api/v1/auth/logout'
const ana = { id: '1', email: 'ana@example.com', verified: true, admin: false }
const FILLS = 'GET /api/v1/fills'

const navbar = () => within(screen.getByRole('navigation', { name: 'Main' }))
const opener = () => navbar().findByRole('button', { name: 'Your account' })

test('the current section is marked, also on its inner pages', async () => {
  fakeApi({ [ME]: [200, ana], [FILLS]: [200, { items: [], next: null }] })
  renderAt('/history/fills')

  expect(await navbar().findByRole('link', { name: 'History' })).toHaveAttribute('aria-current', 'page')
  expect(navbar().getByRole('link', { name: 'Trade' })).not.toHaveAttribute('aria-current')
  expect(navbar().getByRole('link', { name: 'Wallet' })).not.toHaveAttribute('aria-current')
})

test('a visitor sees only what they can use', async () => {
  fakeApi({})
  renderAt('/login')

  expect(await navbar().findByRole('link', { name: 'Log in' })).toHaveAttribute('aria-current', 'page')
  expect(navbar().getByRole('link', { name: 'Create account' })).toHaveAttribute('href', '/register')
  expect(navbar().getByRole('link', { name: 'Trade' })).toBeInTheDocument()
  expect(navbar().queryByRole('link', { name: 'Wallet' })).not.toBeInTheDocument()
  expect(navbar().queryByRole('button', { name: 'Your account' })).not.toBeInTheDocument()
})

test('the account menu shows who is logged in, and closes after a choice', async () => {
  fakeApi({ [ME]: [200, ana] })
  renderAt('/account')
  expect(await opener()).toHaveAttribute('aria-expanded', 'false')
  expect(navbar().queryByText('ana@example.com')).not.toBeInTheDocument()

  await userEvent.click(await opener())
  expect(await opener()).toHaveAttribute('aria-expanded', 'true')
  expect(navbar().getByText('ana@example.com')).toBeInTheDocument()
  expect(navbar().queryByRole('link', { name: 'Admin' })).not.toBeInTheDocument()

  await userEvent.click(navbar().getByRole('link', { name: 'Account' }))
  expect(navbar().queryByText('ana@example.com')).not.toBeInTheDocument()
})

test('the account menu closes with Escape, a click elsewhere, or the Tab key', async () => {
  fakeApi({ [ME]: [200, ana] })
  renderAt('/account')
  const isOpen = () => navbar().queryByRole('button', { name: 'Log out' }) !== null

  await userEvent.click(await opener())
  await userEvent.tab()
  expect(navbar().getByRole('link', { name: 'Account' })).toHaveFocus()
  await userEvent.keyboard('{Escape}')
  expect(isOpen()).toBe(false)
  expect(await opener()).toHaveFocus()

  await userEvent.click(await opener())
  expect(isOpen()).toBe(true)
  await userEvent.click(screen.getByRole('main'))
  expect(isOpen()).toBe(false)

  await userEvent.click(await opener())
  await userEvent.tab({ shift: true })
  expect(isOpen()).toBe(false)
  expect(navbar().getByRole('link', { name: 'History' })).toHaveFocus()
})

test('an admin finds the simulation control in the account menu', async () => {
  fakeApi({ [ME]: [200, { ...ana, admin: true }] })
  renderAt('/account')
  await userEvent.click(await opener())
  expect(navbar().getByRole('link', { name: 'Admin' })).toHaveAttribute('href', '/admin')
})

test('a failed logout is not kept secret', async () => {
  fakeApi({ [ME]: [200, ana], [LOGOUT]: [503, apiError('unavailable', "This isn't available right now.")] })
  renderAt('/account')
  await userEvent.click(await opener())
  await userEvent.click(navbar().getByRole('button', { name: 'Log out' }))
  expect(await navbar().findByRole('alert')).toHaveTextContent("This isn't available right now.")
})
