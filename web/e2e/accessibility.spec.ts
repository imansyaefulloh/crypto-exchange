import { expect, test, type Locator, type Page } from '@playwright/test'
import { findBarriers } from './audit'
import { linkFromEmail, newEmail, newTrader, orderSide } from './helpers'

const PHONE = { width: 375, height: 667 }

/** Moves with the Tab key until the element has the focus, like a person without a mouse. */
async function tabTo(page: Page, target: Locator) {
  await expect(target).toBeEnabled()
  for (let i = 0; i < 80; i++) {
    if (await target.evaluate((e) => e === document.activeElement)) {
      // Without a visible frame, nobody would know where they are.
      expect(await target.evaluate((e) => getComputedStyle(e).outlineStyle)).not.toBe('none')
      return
    }
    await page.keyboard.press('Tab')
  }
  throw new Error(`the Tab key never reaches ${target.toString()}`)
}

async function typeInto(page: Page, field: string | Locator, text: string) {
  await tabTo(page, typeof field === 'string' ? page.getByLabel(field) : field)
  await page.keyboard.type(text)
}

test('every page is accessible, on a desktop and on a phone', async ({ browser }) => {
  test.setTimeout(120_000)
  const problems: string[] = []
  const titles = new Map<string, string>()
  const check = async (page: Page, paths: string[]) => {
    page.on('console', (message) => {
      if (message.text().includes('Content Security Policy')) problems.push(message.text())
    })
    for (const path of paths) {
      await page.goto(path)
      await expect(page.getByRole('heading', { level: 1 })).toBeAttached()
      await expect(page.getByText('Loading…')).toHaveCount(0)
      titles.set(await page.title(), path)
      for (const size of [{ width: 1280, height: 800 }, PHONE]) {
        await page.setViewportSize(size)
        problems.push(...(await findBarriers(page)).map((p) => `${path} at ${String(size.width)}: ${p}`))
      }
    }
  }
  const visitor = await (await browser.newContext()).newPage()
  const forVisitors = ['/', '/login', '/register', '/forgot-password', '/trade/BTCUSDT-PERP', '/nothing-here']
  await check(visitor, forVisitors)

  const trader = await newTrader(browser, '5000')
  await trader.goto('/trade/BTCUSDT-PERP')
  await orderSide(trader, 'Buy').getByLabel('Price in USDT').fill('31000.1')
  await orderSide(trader, 'Buy').getByLabel(/^Size in/).fill('0.1')
  await trader.getByRole('button', { name: 'Buy / Long' }).click()
  await trader.getByRole('tab', { name: 'Open orders (1)' }).click()
  await expect(trader.getByRole('region', { name: 'Open orders' }).getByRole('cell', { name: 'Open', exact: true })).toBeVisible()
  await trader.getByRole('radio', { name: 'Market' }).check()
  await orderSide(trader, 'Buy').getByLabel(/^Size in/).fill('0.01')
  await trader.getByRole('button', { name: 'Buy / Long' }).click()
  await expect(trader.getByText('Your order was filled.')).toBeVisible()
  const lists = ['orders', 'triggers', 'fills', 'funding', 'liquidations'].map((list) => `/history/${list}`)
  const forTraders = ['/trade/ETHUSDT-PERP', '/wallet', '/account', ...lists]
  await check(trader, [...forTraders, '/trade/BTCUSDT-PERP'])

  // Popups are checked too, and the keyboard can open, use, and leave them.
  const chart = trader.getByRole('region', { name: 'Chart' })
  const place = await chart.evaluate((e) => e.getBoundingClientRect().height)
  for (const [name, first] of [
    [/^Leverage/, trader.getByRole('slider', { name: 'Leverage' })],
    ['What is funding?', trader.getByRole('button', { name: 'Got it' })],
  ] as const) {
    const opener = trader.getByRole('button', { name })
    await opener.focus()
    await trader.keyboard.press('Enter')
    await expect(first).toBeFocused()
    problems.push(...(await findBarriers(trader)).map((p) => `popup ${String(name)}: ${p}`))
    expect(await chart.evaluate((e) => e.getBoundingClientRect().height), 'a popup moves nothing').toBe(place)
    await trader.keyboard.press('Escape')
    await expect(trader.getByRole('dialog')).toHaveCount(0)
    await expect(opener).toBeFocused()
  }

  expect(problems).toEqual([])
  expect(titles.size, 'every page has its own title').toBe(forVisitors.length + forTraders.length)
})

test('register, deposit, and trade on a phone with only a keyboard', async ({ page }) => {
  await page.setViewportSize(PHONE)
  const email = newEmail()
  await page.goto('/register')
  await typeInto(page, 'Email', email)
  await typeInto(page, 'Password', 'a long password')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()
  await page.goto(await linkFromEmail(page.request, email, 'Verify your email'))
  await tabTo(page, page.getByRole('button', { name: 'Verify my email' }))
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Your email is verified' })).toBeVisible()

  await page.goto('/login')
  await typeInto(page, 'Email', email)
  await typeInto(page, 'Password', 'a long password')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Your account' })).toBeVisible()

  await tabTo(page, page.getByRole('link', { name: 'Wallet' }))
  await page.keyboard.press('Enter')
  await typeInto(page, 'Amount in USDT', '1000')
  await page.keyboard.press('Enter')
  await expect(page.getByLabel('Balance').getByText('1,000.00 USDT').first()).toBeVisible()

  await tabTo(page, page.getByRole('link', { name: 'Trade', exact: true }))
  await page.keyboard.press('Enter')
  await tabTo(page, page.getByRole('radio', { name: 'Limit' }))
  await page.keyboard.press('ArrowRight') // Arrow keys move inside a group of choices.
  await expect(page.getByRole('radio', { name: 'Market' })).toBeChecked()
  await typeInto(page, orderSide(page, 'Buy').getByLabel(/^Size in/), '0.01')
  await tabTo(page, page.getByRole('button', { name: 'Buy / Long' }))
  await page.keyboard.press('Space')
  await expect(page.getByText('Your order was filled.')).toBeVisible()

  const positions = page.getByRole('region', { name: 'Positions' })
  await tabTo(page, positions.getByRole('button', { name: /^Close/ }))
  await page.keyboard.press('Enter')
  await expect(positions.getByText('You have no open positions.')).toBeVisible()
})
