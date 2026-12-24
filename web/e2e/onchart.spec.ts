import { expect, test } from '@playwright/test'
import { newTrader, orderSide, read } from './helpers'

interface Account {
  positions: { side: string; quantity: string; leverage: number }[]
}

test('a trade is on the chart, where it can be flipped and closed', async ({ browser }) => {
  const page = await newTrader(browser, '1000')
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  await page.goto('/trade/ETHUSDT-PERP')
  await page.getByLabel('Market', { exact: true }).check()
  await orderSide(page, 'Buy').getByLabel(/^Size in/).fill('0.21')
  await orderSide(page, 'Buy').getByRole('button', { name: /^Buy \// }).click()

  const labels = page.getByRole('list', { name: 'Your trades on the chart' })
  const position = labels.getByRole('listitem').filter({ hasText: 'Long 0.21' })
  await expect(position).toContainText('USDT')

  // A limit order just below the price waits.
  await page.getByLabel('Limit', { exact: true }).check()
  const bid = await read<{ bids: [string, string][] }>(page, '/markets/ETHUSDT-PERP/book').then((b) => Number(b.bids[0]?.[0]))
  await orderSide(page, 'Buy').getByLabel('Price in USDT').fill((bid - 1).toFixed(1))
  await orderSide(page, 'Buy').getByLabel(/^Size in/).fill('0.05')
  await orderSide(page, 'Buy').getByRole('button', { name: /^Buy \// }).click()
  await expect(labels.getByText('Limit buy')).toHaveCount(1)
  await labels.getByRole('button', { name: 'Cancel order' }).click()
  await expect(labels.getByText('Limit buy')).toHaveCount(0)

  await position.getByRole('button', { name: 'Flip position' }).click()
  const dialog = page.getByRole('dialog', { name: 'Flip your position?' })
  await dialog.getByRole('button', { name: 'Flip to short' }).click()
  const short = labels.getByRole('listitem').filter({ hasText: 'Short 0.21' })
  await expect(short).toBeVisible()
  const { positions } = await read<Account>(page, '/account')
  expect(positions).toMatchObject([{ side: 'short', quantity: '0.21', leverage: 10 }])

  await page.getByRole('button', { name: 'Trades on the chart' }).click()
  await page.getByRole('checkbox', { name: 'Positions' }).uncheck()
  await expect(short).toHaveCount(0)
  await page.getByRole('checkbox', { name: 'Positions' }).check()
  await page.keyboard.press('Escape')

  await short.getByRole('button', { name: 'Close position' }).click()
  await expect(labels.getByRole('listitem')).toHaveCount(0)
  await expect(page.getByText('You have no open positions.')).toBeVisible()
  expect(errors).toEqual([])
})
