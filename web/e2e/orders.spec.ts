import { expect, test } from '@playwright/test'
import { deposit, orderSide, signUp } from './helpers'

test('place and cancel a limit order in each market', async ({ page }) => {
  await signUp(page)
  await deposit(page, '1000')

  for (const { symbol, price, quantity } of [
    { symbol: 'BTCUSDT-PERP', price: '31000.1', quantity: '0.1' },
    { symbol: 'ETHUSDT-PERP', price: '1600.01', quantity: '0.5' },
  ]) {
    await page.goto(`/trade/${symbol}`)
    const buy = orderSide(page, 'Buy')
    await buy.getByLabel('Price in USDT').fill(price)
    await buy.getByLabel(/^Size in/).fill(quantity)
    await buy.getByRole('button', { name: 'Buy / Long' }).click()

    await page.getByRole('tab', { name: /^Open orders/ }).click()
    const orders = page.getByRole('region', { name: 'Open orders' })
    await expect(orders.getByRole('cell', { name: 'Open', exact: true })).toBeVisible()
    await orders.getByRole('button', { name: 'Cancel', exact: true }).click()
    await expect(orders.getByText('You have no open orders.')).toBeVisible()
  }

  await page.goto('/wallet')
  await expect(page.getByLabel('Balance').getByText('1,000.00 USDT').first()).toBeVisible()
})
