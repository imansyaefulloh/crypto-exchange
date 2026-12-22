import { expect, test, type Page } from '@playwright/test'
import { deposit, markPrice, signUp } from './helpers'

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

  // Prices move all the time, but never by 1% within this test.
  const price = (await markPrice(ana)).toFixed(2)
  await order(ana, 'Sell / Short', price, '0.5')
  await expect(ana.getByRole('region', { name: 'Open orders' }).getByRole('cell', { name: 'Open', exact: true })).toBeVisible()
  await ben.getByText('Leverage 10x').click()
  await ben.getByLabel('New leverage').fill('20')
  await ben.getByRole('button', { name: 'Change leverage' }).click()
  await expect(ben.getByText('Leverage 20x')).toBeVisible()
  await ben.getByLabel('Market', { exact: true }).check()
  await ben.getByLabel(/^Quantity in/).fill('0.5')
  await ben.getByRole('button', { name: 'Buy / Long' }).click()

  const positions = (page: Page) => page.getByRole('region', { name: 'Positions' })
  await expect(positions(ben).getByText('Long 20x')).toBeVisible()
  await expect(positions(ana).getByText('Short 10x')).toBeVisible()
  const shown = (value: number) => value.toLocaleString('en-US', { minimumFractionDigits: 2 })
  await expect(positions(ben).getByText(shown(Number(price))).first()).toBeVisible()

  // Nobody has reloaded a page. Both see the same trade.
  for (const page of [ana, ben]) {
    const trades = page.getByRole('region', { name: 'Recent trades' })
    await expect(trades.getByRole('row', { name: `${shown(Number(price))} bought 0.50` }).first()).toBeVisible()
  }

  // Both close again, so that nothing stays behind for other tests.
  await order(ana, 'Buy / Long', price, '0.5')
  await expect(ana.getByRole('region', { name: 'Open orders' }).getByRole('cell', { name: 'Open', exact: true })).toBeVisible()
  await ben.getByRole('button', { name: 'Close ETHUSDT-PERP' }).click()
  await expect(positions(ana).getByText('You have no open positions.')).toBeVisible()
  await expect(positions(ben).getByText('You have no open positions.')).toBeVisible()

  await ben.goto('/history/fills')
  await expect(ben.getByRole('cell', { name: 'Taker' })).toHaveCount(2)
})
