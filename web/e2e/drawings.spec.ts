import { expect, test, type Page } from '@playwright/test'
import { findBarriers } from './audit'
import { withHistory } from './helpers'

const saved = (page: Page) =>
  page.evaluate(() => JSON.parse(localStorage.getItem('drawings:BTCUSDT-PERP') ?? '[]') as { kind: string; points: { time: number; price: number }[] }[])

/** Moves the mouse to places on the chart, given from 0 to 1. */
async function mouse(page: Page) {
  const box = await page.getByRole('img', { name: /The last price is/ }).boundingBox()
  if (!box) throw new Error('no chart')
  const move = (x: number, y: number, steps = 4) => page.mouse.move(box.x + box.width * x, box.y + box.height * y, { steps })
  return {
    click: async (x: number, y: number) => { await move(x, y); await page.mouse.down(); await page.mouse.up() },
    drag: async (from: [number, number], to: [number, number]) => { await move(...from); await page.mouse.down(); await move(...to); await page.mouse.up() },
  }
}

test('a drawing can be made, moved, locked, and deleted, and it survives a reload', async ({ page }) => {
  // Without live prices. A quick move would shift the chart while the mouse is on its way.
  await page.routeWebSocket(/\/ws$/, () => {})
  await withHistory(page, 'BTCUSDT-PERP')
  await page.setViewportSize({ width: 1911, height: 960 })
  await page.goto('/trade/BTCUSDT-PERP')
  let { click, drag } = await mouse(page)
  await page.getByRole('button', { name: 'Trendline', exact: true }).click()
  await click(0.3, 0.6)
  await click(0.5, 0.3)
  await expect(page.getByRole('toolbar', { name: 'Trendline' })).toBeVisible()
  const [line] = await saved(page)
  expect(line?.points).toHaveLength(2)
  expect(await findBarriers(page)).toEqual([])

  // It stays at the same place in time, so after a reload we find it there again.
  await page.reload()
  ;({ click, drag } = await mouse(page))
  await drag([0.4, 0.45], [0.45, 0.35])
  await expect.poll(async () => (await saved(page))[0]?.points[0]?.price).toBeGreaterThan(line?.points[0]?.price ?? 0)
  const moved = await saved(page)
  expect(moved[0]?.points[0]?.time).toBeGreaterThan(line?.points[0]?.time ?? 0)

  // Locked: a drag moves the chart below it, or nothing, but never the line.
  await page.getByRole('button', { name: 'Lock Trendline' }).click()
  await drag([0.45, 0.35], [0.4, 0.45])
  await page.keyboard.press('Delete')
  expect(await saved(page)).toEqual([{ ...moved[0], locked: true }])
  await page.getByRole('button', { name: 'Unlock Trendline' }).click()
  await page.getByRole('button', { name: 'Delete Trendline' }).click()
  expect(await saved(page)).toEqual([])
})

test('a quick measurement is never saved', async ({ page }) => {
  await page.setViewportSize({ width: 1911, height: 960 })
  await page.goto('/trade/BTCUSDT-PERP')
  const { click } = await mouse(page)
  await page.keyboard.down('Shift')
  await click(0.3, 0.6)
  await page.keyboard.up('Shift')
  await click(0.5, 0.3)
  expect(await saved(page)).toEqual([])
})

test('the drawing tools and their menus fit on every screen', async ({ page }) => {
  for (const size of [{ width: 1366, height: 768 }, { width: 1911, height: 960 }, { width: 3840, height: 2000 }]) {
    await page.setViewportSize(size)
    await page.goto('/trade/BTCUSDT-PERP')
    const bar = page.getByRole('toolbar', { name: 'Drawing tools' })
    await expect(bar.getByRole('button', { name: /^Delete all drawings/ })).toBeInViewport({ ratio: 1 })
    for (const name of ['Trend tools', 'Fibonacci tools', 'Forecasting and measurement tools', 'Brushes, arrows, and shapes', 'Magnet modes']) {
      await bar.getByRole('button', { name, exact: true }).click()
      const menu = page.getByRole('dialog', { name, exact: true })
      await expect(menu).toBeInViewport({ ratio: 1 })
      const [a, m] = [await bar.boundingBox(), await menu.boundingBox()]
      expect(m && a && m.x - a.x - a.width).toBeLessThan(12)
      expect(await findBarriers(page)).toEqual([])
    }
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).toHaveCount(0)
  }
  // A phone has no room for them.
  await page.setViewportSize({ width: 375, height: 800 })
  await expect(page.getByRole('toolbar', { name: 'Drawing tools' })).toBeHidden()
})

test('with the magnet, a line begins and ends at prices of candles', async ({ page }) => {
  await withHistory(page, 'BTCUSDT-PERP')
  await page.setViewportSize({ width: 1911, height: 960 })
  const answer = page.waitForResponse(/candles\?interval=1m/)
  await page.goto('/trade/BTCUSDT-PERP')
  const candles = (await (await answer).json()) as Record<'time' | 'open' | 'high' | 'low' | 'close', string>[]
  const { click } = await mouse(page)
  await page.getByRole('button', { name: 'Magnet', exact: true }).click()
  await page.getByRole('button', { name: 'Trendline', exact: true }).click()
  await click(0.4, 0.2)
  await click(0.6, 0.7)
  const [line] = await saved(page)
  expect(line?.points).toHaveLength(2)
  for (const point of line?.points ?? []) {
    const candle = candles.find((c) => Date.parse(c.time) / 1000 === point.time)
    expect([candle?.open, candle?.high, candle?.low, candle?.close].map(Number)).toContain(point.price)
  }
})
