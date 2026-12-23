import { expect, test } from '@playwright/test'
import { newTrader } from './helpers'

test('on a desktop, the trade page fills the screen down to its bottom', async ({ browser }) => {
  const page = await newTrader(browser, '1000')
  for (const size of [{ width: 1911, height: 960 }, { width: 2560, height: 1300 }]) {
    await page.setViewportSize(size)
    await page.goto('/trade/BTCUSDT-PERP')
    await expect(page.getByText('You have no open positions.')).toBeVisible()
    const panels = [
      page.getByRole('region', { name: 'Account', exact: true }),
      page.getByRole('tablist', { name: 'Your trading' }).locator('..'),
      page.getByRole('region', { name: 'New order' }),
    ]
    await expect(async () => {
      expect(await page.evaluate(() => document.documentElement.scrollHeight)).toBe(size.height)
      for (const panel of panels) {
        const box = await panel.boundingBox()
        const gap = size.height - (box ? box.y + box.height : 0)
        expect(gap, `gap below ${panel.toString()}`).toBeGreaterThanOrEqual(0)
        expect(gap, `gap below ${panel.toString()}`).toBeLessThanOrEqual(8)
      }
    }).toPass({ timeout: 5_000 })
  }
})
