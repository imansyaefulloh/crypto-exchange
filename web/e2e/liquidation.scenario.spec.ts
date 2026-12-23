import { expect, test } from '@playwright/test'
import { changeLeverage, expectExactLedger, micro, newAdmin, newTrader, orderSide, read } from './helpers'

interface Liquidation {
  symbol: string
  margin: string
  realized_pnl: string
  insured: string
  fee: string
  returned: string
  finished: boolean
}

test('a new user registers, trades, and is liquidated in a crash', async ({ browser }) => {
  const [admin, ana] = await Promise.all([newAdmin(browser), newTrader(browser, '1000')])
  await ana.goto('/trade/BTCUSDT-PERP')
  await changeLeverage(ana, '50')
  await ana.getByLabel('Market', { exact: true }).check()
  await orderSide(ana, 'Buy').getByLabel('Size in BTC').fill('0.1')
  await ana.getByRole('button', { name: 'Buy / Long' }).click()
  await expect(ana.getByRole('region', { name: 'Positions' }).getByText('Long 50x')).toBeVisible()

  // An earlier test may have started something that is still running.
  await admin.getByRole('button', { name: 'Crash' }).click({ timeout: 90_000 })
  await admin.getByRole('button', { name: 'Yes, crash the market' }).click()

  // Ana does nothing. The page tells her.
  await expect(ana.getByRole('alert').getByText(/was liquidated/)).toBeVisible({ timeout: 90_000 })
  await expect(ana.getByText('You have no open positions.')).toBeVisible()

  await ana.goto('/history/liquidations')
  await expect(ana.getByRole('cell', { name: 'Long 0.1' })).toBeVisible()
  const { items } = await read<{ items: Liquidation[] }>(ana, '/liquidations')
  expect(items).toHaveLength(1)
  const l = items[0] as Liquidation
  expect(l.finished).toBe(true)
  // Where the margin went, down to the last millionth.
  expect(micro(l.margin) + micro(l.realized_pnl) + micro(l.insured) - micro(l.fee)).toBe(micro(l.returned))
  await expectExactLedger(ana)
})
