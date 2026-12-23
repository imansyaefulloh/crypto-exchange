import { expect, test } from '@playwright/test'
import { expectExactLedger, micro, newAdmin, newTrader, orderSide, read } from './helpers'

test('a stop-loss closes a position while its owner does nothing', async ({ browser }) => {
  const [admin, ben] = await Promise.all([newAdmin(browser), newTrader(browser, '1000')])
  const pump = admin.getByRole('button', { name: 'Pump' })
  await expect(pump).toBeEnabled({ timeout: 90_000 }) // The crash may still be running.

  await ben.goto('/trade/ETHUSDT-PERP')
  const { mark_price } = (await read<{ symbol: string; mark_price: string }[]>(ben, '/markets')).find(
    (m) => m.symbol === 'ETHUSDT-PERP',
  ) ?? { mark_price: '' }
  const percent = (n: number) => ((Number(mark_price) * n) / 100).toFixed(2)
  await ben.getByLabel('Market', { exact: true }).check()
  const sell = orderSide(ben, 'Sell')
  await sell.getByLabel('Size in ETH').fill('1')
  await sell.getByLabel('TP/SL').check()
  await sell.getByLabel('Take-profit price').fill(percent(80))
  await sell.getByLabel('Stop-loss price').fill(percent(103))
  await ben.getByRole('button', { name: 'Sell / Short' }).click()
  const positions = ben.getByRole('region', { name: 'Positions' })
  await expect(positions.getByText('Short 10x')).toBeVisible()
  await expect(positions.getByText(/\d \/ \d/)).toBeVisible()

  await pump.click()
  await expect(positions.getByText('You have no open positions.')).toBeVisible({ timeout: 90_000 })

  await ben.goto('/history/triggers')
  await expect(ben.getByRole('row', { name: /Stop-loss/ }).getByText('Triggered')).toBeVisible()
  await expect(ben.getByRole('row', { name: /Take-profit/ }).getByText('The other trigger closed the position.')).toBeVisible()
  // It really was the stop-loss, and it kept most of the money.
  expect((await read<{ items: unknown[] }>(ben, '/liquidations')).items).toHaveLength(0)
  expect(micro((await read<{ available: string }>(ben, '/account')).available)).toBeGreaterThan(micro('800.000000'))
  await expectExactLedger(ben)
})
