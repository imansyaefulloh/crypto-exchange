import { expect, test, type Page } from '@playwright/test'
import { deposit, signUp } from './helpers'

const positions = (page: Page) => page.getByRole('region', { name: 'Positions' })

async function marketOrder(page: Page, side: 'Buy / Long' | 'Sell / Short', quantity: string) {
  await page.getByLabel('Market', { exact: true }).check()
  await page.getByLabel(/^Quantity in/).fill(quantity)
  await page.getByRole('button', { name: side }).click()
}

// The market maker takes the other side, so nobody has to wait for anybody.
test('two people trade in a live market', async ({ browser }) => {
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

  await ben.getByText('Leverage 10x').click()
  await ben.getByLabel('New leverage').fill('20')
  await ben.getByRole('button', { name: 'Change leverage' }).click()
  await expect(ben.getByText('Leverage 20x')).toBeVisible()

  // An unusual quantity, so that both can find this trade among others.
  await Promise.all([marketOrder(ana, 'Sell / Short', '0.43'), marketOrder(ben, 'Buy / Long', '0.37')])
  await expect(positions(ana).getByText('Short 10x')).toBeVisible()
  await expect(positions(ben).getByText('Long 20x')).toBeVisible()

  // Nobody has reloaded a page. Both see both trades.
  for (const page of [ana, ben]) {
    const trades = page.getByRole('region', { name: 'Recent trades' })
    await expect(trades.getByRole('row', { name: /sold 0\.43/ }).first()).toBeVisible()
    await expect(trades.getByRole('row', { name: /bought 0\.37/ }).first()).toBeVisible()
  }

  for (const page of [ana, ben]) {
    await page.getByRole('button', { name: 'Close ETHUSDT-PERP' }).click()
    await expect(positions(page).getByText('You have no open positions.')).toBeVisible()
  }
  await ben.goto('/history/fills')
  await expect(ben.getByRole('cell', { name: 'Taker' })).toHaveCount(2)
})
