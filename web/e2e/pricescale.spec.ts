import { expect, test, type Page } from '@playwright/test'
import { newTrader, orderSide, withHistory } from './helpers'

const chart = (page: Page) => page.getByRole('img', { name: /^Price chart/ })

/** Opens the menu with a right click on the prices, and chooses something. */
async function choose(page: Page, name: string) {
  const box = (await chart(page).boundingBox()) ?? { x: 0, y: 0, width: 0, height: 0 }
  await page.mouse.click(box.x + box.width - 20, box.y + 100, { button: 'right' })
  await page.getByRole('menuitemcheckbox', { name }).click()
  await expect(page.getByRole('menu')).toHaveCount(0)
  await page.waitForTimeout(200) // The chart paints a moment later.
}

test('the menu of the price scale changes how the chart is drawn', async ({ browser }) => {
  const page = await newTrader(browser, '1000')
  await withHistory(page, 'ETHUSDT-PERP', 0.03) // Large ones, so that the liquidation price isn't far outside.
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  await page.goto('/trade/ETHUSDT-PERP')
  await page.getByLabel('Market', { exact: true }).check()
  await orderSide(page, 'Buy').getByLabel(/^Size in/).fill('0.21')
  await orderSide(page, 'Buy').getByRole('button', { name: /^Buy \// }).click()

  // The two lines of a position show where the prices are.
  const labels = page.getByRole('list', { name: 'Your trades on the chart' }).getByRole('listitem')
  const y = async (text: string) => (await labels.filter({ hasText: text }).boundingBox())?.y ?? 0
  const distance = async () => (await y('Liquidation')) - (await y('Long 0.21'))
  await expect(labels).toHaveCount(2)
  await page.waitForTimeout(300)
  // How far they are apart depends on the market. When a line is outside the
  // chart, the labels can even touch. But their order is always the same.
  expect(await distance()).toBeGreaterThan(0)

  await choose(page, 'Invert scale')
  expect(await distance()).toBeLessThan(0)
  await choose(page, 'Invert scale')
  const normal = await distance()
  expect(normal).toBeGreaterThan(0)

  await choose(page, 'Lock price to bar ratio')
  expect(Math.abs((await distance()) - normal)).toBeLessThan(6)
  await chart(page).hover()
  // Each step shows 10% more candles, so the distance must shrink to 1/1.1. That
  // can't be seen while a line is outside the chart and its label waits at the edge.
  let [last, inStep] = [await distance(), 0]
  for (let step = 0; step < 35 && inStep < 3; step++) {
    await page.mouse.wheel(0, 100)
    await page.waitForTimeout(100)
    const now = await distance()
    inStep = now / last > 0.87 && now / last < 0.95 ? inStep + 1 : 0
    last = now
  }
  expect(inStep).toBe(3)
  await choose(page, 'Auto (fits data to screen)')

  for (const name of ['Countdown to bar close', 'Scale price chart only']) await choose(page, name)
  await page.reload()
  await page.getByRole('button', { name: 'Price scale' }).click()
  await expect(page.getByRole('menuitemcheckbox', { name: 'Countdown to bar close' })).toBeChecked()
  await expect(page.getByRole('menuitemcheckbox', { name: 'Scale price chart only' })).toBeChecked()
  await expect(page.getByRole('menuitemcheckbox', { name: 'Auto (fits data to screen)' })).toBeChecked()
  expect(errors).toEqual([])
})

test('the menu of the price scale stays on the screen', async ({ page }) => {
  await page.goto('/trade/BTCUSDT-PERP')
  for (const [width, height] of [[1280, 720], [390, 844]] as const) {
    await page.setViewportSize({ width, height })
    await page.getByRole('button', { name: 'Price scale' }).click()
    const box = (await page.getByRole('menu').boundingBox()) ?? { x: -1, y: -1, width: 0, height: 0 }
    expect(box.x).toBeGreaterThanOrEqual(0)
    expect(box.y).toBeGreaterThanOrEqual(0)
    expect(box.x + box.width).toBeLessThanOrEqual(width)
    expect(box.y + box.height).toBeLessThanOrEqual(height)
    await page.keyboard.press('Escape')
  }
})
