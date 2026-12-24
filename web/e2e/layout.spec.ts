import { expect, test } from '@playwright/test'
import { findBarriers } from './audit'
import { newTrader, orderSide, withHistory } from './helpers'

test('on a desktop, the trade page fills the screen, and the chart gets 65% of it', async ({ browser }) => {
  const page = await newTrader(browser, '1000')
  for (const size of [{ width: 1911, height: 960 }, { width: 2560, height: 1300 }, { width: 3840, height: 2000 }]) {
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

    // On a larger screen, the text grows, and the book uses its whole height.
    const text = await page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).fontSize))
    expect(Math.round(text)).toBe({ 1911: 16, 2560: 18, 3840: 22 }[size.width])
    const book = page.getByRole('region', { name: 'Order book' })
    await expect(async () => {
      const last = await book.getByRole('rowgroup', { name: 'Buy orders' }).boundingBox()
      const end = await book.getByText(/^Buy \d/).boundingBox()
      expect((end?.y ?? 0) - (last ? last.y + last.height : 0)).toBeLessThan(size.height * 0.05)
      expect(last && end && last.y + last.height <= end.y).toBe(true)
    }).toPass({ timeout: 5_000 })

    const height = async (name: string) => (await page.getByRole('region', { name }).boundingBox())?.height ?? 0
    const chart = await height('Chart')
    expect(chart / (chart + (await height('New order')))).toBeCloseTo(0.65, 2)

    // The whole form is visible, and using it moves nothing.
    const buy = orderSide(page, 'Buy')
    await expect(buy.getByText('Max', { exact: true })).toBeInViewport({ ratio: 1 })
    await buy.getByLabel('Size in BTC').fill('0.01')
    await buy.getByLabel('TP/SL').check()
    await buy.getByLabel('Take-profit price').fill('90000')
    expect(await height('Chart')).toBe(chart)
    await expect(buy.getByRole('button', { name: 'Buy / Long' })).toBeInViewport({ ratio: 1 })
  }

  // A small laptop has no room for 65%, but still shows everything.
  await page.setViewportSize({ width: 1366, height: 768 })
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollHeight)).toBe(768)
  await expect(orderSide(page, 'Buy').getByText('Max', { exact: true })).toBeInViewport({ ratio: 1 })
})

test('hiding the account gives its room to the positions', async ({ browser }) => {
  const page = await newTrader(browser, '1000')
  await page.setViewportSize({ width: 1911, height: 960 })
  await page.goto('/trade/BTCUSDT-PERP')
  const account = page.getByRole('region', { name: 'Account', exact: true })
  const lists = page.getByRole('tablist', { name: 'Your trading' })
  const width = async (of: typeof account) => (await of.boundingBox())?.width ?? 0
  await expect(account.getByText('Total value')).toBeVisible()
  const before = await width(lists)

  await page.getByRole('button', { name: 'Hide the account' }).click()
  await expect(account.getByText('Total value')).toBeHidden()
  expect(await width(account)).toBeLessThan(40)
  expect(await width(lists)).toBeGreaterThan(before + 150)

  // A phone shows the sections below each other, so nothing is hidden there.
  await page.setViewportSize({ width: 375, height: 800 })
  await expect(account.getByText('Total value')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Show the account' })).toBeHidden()

  await page.setViewportSize({ width: 1911, height: 960 })
  await page.reload()
  await page.getByRole('button', { name: 'Show the account' }).click()
  await expect(account.getByText('Total value')).toBeVisible()
  expect(await width(lists)).toBe(before)
})

test('the timeframe popup opens at its arrow and stays on the screen', async ({ browser }) => {
  const page = await (await browser.newContext()).newPage()
  for (const width of [1911, 375]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/trade/BTCUSDT-PERP')
    const arrow = page.getByRole('button', { name: 'More timeframes' })
    await arrow.click()
    const popup = page.getByRole('dialog', { name: 'Timeframes' })
    const [a, p] = [await arrow.boundingBox(), await popup.boundingBox()]
    if (!a || !p) throw new Error('nothing to measure')
    expect(Math.abs(p.y - a.y - a.height)).toBeLessThan(10)
    expect(p.x).toBeGreaterThanOrEqual(0)
    expect(p.x + p.width).toBeLessThanOrEqual(width)
    expect(p.x).toBeLessThanOrEqual(a.x + 1) // The browser rounds one of them.
    expect(p.x + p.width).toBeGreaterThan(a.x)
    await popup.getByRole('button', { name: 'Edit' }).click()
    expect(await findBarriers(page)).toEqual([])
    await popup.getByRole('button', { name: 'Pin 2H' }).click()
    await popup.getByRole('button', { name: 'Save' }).click()
    await page.getByRole('button', { name: '2H' }).click()
    await expect(page.getByRole('img', { name: /2h candles. The last price/ })).toBeVisible()

    // A custom interval is joined from shorter candles.
    await page.getByRole('button', { name: 'More timeframes' }).click()
    await popup.getByRole('button', { name: 'Add a custom interval' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add custom interval' })
    await dialog.getByLabel('Interval').fill('60')
    await expect(dialog.getByText('Choose a whole number from 1 to 59.')).toBeVisible()
    expect(await findBarriers(page)).toEqual([])
    await dialog.getByLabel('Interval').fill('7')
    await page.keyboard.press('Enter')
    await expect(page.getByRole('img', { name: /7m candles. The last price/ })).toBeVisible()
    await page.getByRole('button', { name: '7m, more timeframes' }).click()
    await popup.getByRole('button', { name: 'Delete custom intervals' }).click()
    expect(await findBarriers(page)).toEqual([])
    const end = await popup.boundingBox()
    expect(end && end.y + end.height).toBeLessThanOrEqual(900)
    await popup.getByRole('button', { name: 'Delete 7m' }).click()
    await expect(popup.getByRole('button', { name: 'Delete 7m' })).toBeHidden()
    await page.evaluate(() => { localStorage.clear() })
  }
})

test('every chart type draws, and its menu stays on the screen', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  for (const [width, types] of [[1911, ['Bars', 'Hollow candles', 'Heikin Ashi', 'Line', 'Area', 'Baseline', 'Renko', 'Line break', 'Kagi', 'Point & figure']], [375, ['Bars']]] as const) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/trade/BTCUSDT-PERP')
    await expect(page.getByRole('img', { name: /1m candles. The last price/ })).toBeVisible()
    for (const type of types) {
      await page.getByRole('button', { name: /^Chart type/ }).click()
      const menu = page.getByRole('dialog', { name: 'Chart type' })
      await expect(menu).toBeInViewport({ ratio: 1 })
      if (type === 'Bars') expect(await findBarriers(page)).toEqual([])
      await menu.getByRole('button', { name: type, exact: true }).click()
      await expect(page.getByRole('img', { name: new RegExp(`1m candles as ${type}. The last price`) })).toBeVisible()
    }
    await page.evaluate(() => { localStorage.clear() })
  }
  expect(errors).toEqual([])
})

test('the outline of a focused field never covers its label', async ({ browser }) => {
  const page = await newTrader(browser, '1000')
  await page.setViewportSize({ width: 1911, height: 960 })
  await page.goto('/trade/BTCUSDT-PERP')
  const buy = orderSide(page, 'Buy')
  await buy.getByLabel('TP/SL').check()
  await buy.getByLabel('Stop-loss price').focus()
  const outline = await buy.getByLabel('Stop-loss price').evaluate((e) => [getComputedStyle(e).outlineStyle, getComputedStyle(e).outlineOffset])
  expect(outline).toEqual(['solid', '-2px'])
})

test('every indicator has its name on its own part of the chart', async ({ page }) => {
  await withHistory(page, 'BTCUSDT-PERP')
  await page.setViewportSize({ width: 1600, height: 1000 })
  await page.goto('/trade/BTCUSDT-PERP')
  await page.getByRole('button', { name: 'Indicators', exact: true }).click()
  const popup = page.getByRole('dialog', { name: 'Indicators' })
  for (const name of ['Moving Average', 'Relative Strength Index', 'MACD', 'Cumulative Volume Delta', 'Average True Range']) await popup.getByRole('button', { name: `Add ${name}`, exact: true }).click()
  await popup.getByRole('button', { name: 'Close', exact: true }).click()
  const rows = page.getByRole('list', { name: 'Indicators on the chart' }).getByRole('listitem')
  const tops = async () => Promise.all((await rows.all()).map(async (row) => (await row.boundingBox())?.y ?? 0))
  const gaps = async () => { const all = await tops(); return all.slice(1).map((y, i) => y - (all[i] ?? 0)) }
  await expect.poll(async () => Math.min(...(await gaps()))).toBeGreaterThan(60)

  // They follow when the line between two charts is dragged.
  const before = await tops()
  await page.mouse.move(500, (before[1] ?? 0) - 4)
  await page.mouse.down()
  await page.mouse.move(500, (before[1] ?? 0) - 64, { steps: 5 })
  await page.mouse.up()
  await expect.poll(async () => (await tops())[1]).toBeLessThan((before[1] ?? 0) - 40)

  // The last candles have a value in each of them, and everything is still there after a reload.
  await page.reload()
  await expect(rows).toHaveCount(5)
  for (const row of await rows.all()) await expect(row).toHaveText(/\d+\.\d+/)
})
