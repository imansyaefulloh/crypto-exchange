import { expect, test } from '@playwright/test'
import { logIn, newEmail, registerAndVerify } from './helpers'

test('a deposit travels through every service into the wallet', async ({ page }) => {
  const email = newEmail()
  await registerAndVerify(page, email, 'a long password')
  await logIn(page, email, 'a long password')
  await page.getByRole('link', { name: 'Wallet' }).click()
  await expect(page.getByText('No activity yet.')).toBeVisible()

  await page.getByLabel('Amount in USDT').fill('1234.56')
  await page.getByRole('button', { name: 'Deposit' }).click()

  await expect(page.getByLabel('Balance').getByText('1,234.56 USDT')).toBeVisible()
  await expect(page.getByRole('row', { name: /Deposit \+1,234.56 USDT/ })).toBeVisible()

  await page.getByLabel('Amount in USDT').fill('10000.01')
  await page.getByRole('button', { name: 'Deposit' }).click()
  await expect(page.getByRole('alert')).toContainText('10,000 USDT')
})
