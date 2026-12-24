import { expect, test } from '@playwright/test'
import { linkFromEmail, logIn, newEmail, registerAndVerify } from './helpers'

test('register, verify, log in, and reset the password', async ({ page, browser }) => {
  const email = newEmail()
  await registerAndVerify(page, email, 'the first password')
  await logIn(page, email, 'the first password')
  await expect(page.getByText('Email verified')).toBeVisible()
  await page.reload()
  await expect(page.getByText('Email verified')).toBeVisible()

  // Reset from another browser, like someone who lost their laptop.
  const other = await browser.newContext()
  const phone = await other.newPage()
  await phone.goto('/forgot-password')
  await phone.getByLabel('Email').fill(email)
  await phone.getByRole('button', { name: 'Send a reset link' }).click()
  await phone.goto(await linkFromEmail(phone.request, email, 'Reset your password'))
  await expect(phone).toHaveURL(/reset-password$/)
  await phone.getByLabel('New password', { exact: true }).fill('the second password')
  await phone.getByLabel('Confirm new password').fill('the second password')
  await phone.getByRole('button', { name: 'Change password' }).click()
  await expect(phone.getByRole('heading', { name: 'Password changed' })).toBeVisible()

  // The laptop is logged out, and the old password no longer works.
  await page.goto('/account')
  await expect(page.getByRole('heading', { name: 'Log in' })).toBeVisible()
  await logIn(page, email, 'the first password')
  await expect(page.getByRole('alert')).toHaveText('The email or password is wrong.')
  await logIn(page, email, 'the second password')
  await expect(page.getByRole('heading', { name: 'Your account' })).toBeVisible()
  await other.close()
})
