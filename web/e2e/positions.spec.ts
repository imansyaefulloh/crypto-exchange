import { expect, test, type Page } from '@playwright/test'
import { deposit, signUp } from './helpers'

async function order(page: Page, side: 'Buy / Long' | 'Sell / Short', price: string, quantity: string) {
  await page.getByLabel('Price in USDT').fill(price)
  await page.getByLabel(/^Quantity in/).fill(quantity)
  await page.getByRole('button', { name: side }).click()
}

test('two people trade with each other', async ({ browser }) => {
  const [ana, ben] = await Promise.all(
    ['ana', 'ben'].map(async () => {
      const page = await (await browser.newContext()).newPage()
      await signUp(page)
      await deposit(page, '1000')
      await page.goto('/trade/ETHUSDT-PERP')
      return page
    }),
  )
  if (!ana || !ben) throw new Error('unreachable')

  await order(ana, 'Sell / Short', '3000', '0.5')
  await expect(ana.getByRole('region', { name: 'Open orders' }).getByRole('cell', { name: 'Open', exact: true })).toBeVisible()
  await order(ben, 'Buy / Long', '3000', '0.5')

  const positions = (page: Page) => page.getByRole('region', { name: 'Positions' })
  await expect(positions(ben).getByText('Long 10x')).toBeVisible()
  await expect(positions(ana).getByText('Short 10x')).toBeVisible()
  // 0.5 ETH at 3,000 with 10x leverage.
  await expect(positions(ben).getByText('150.00 USDT')).toBeVisible()

  // Both close again, so that nothing stays behind for other tests.
  await order(ben, 'Sell / Short', '3000', '0.5')
  await expect(ben.getByRole('region', { name: 'Open orders' }).getByRole('cell', { name: 'Open', exact: true })).toBeVisible()
  await order(ana, 'Buy / Long', '3000', '0.5')
  await expect(positions(ana).getByText('You have no open positions.')).toBeVisible()
  await expect(positions(ben).getByText('You have no open positions.')).toBeVisible()

  await ben.goto('/history/fills')
  await expect(ben.getByRole('cell', { name: 'Maker' })).toBeVisible()
  await expect(ben.getByRole('cell', { name: 'Taker' })).toBeVisible()
})
