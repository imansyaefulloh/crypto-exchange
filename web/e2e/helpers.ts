import { execFile } from 'node:child_process'
import { expect, type APIRequestContext, type Browser, type Page } from '@playwright/test'

const MAILPIT = 'http://localhost:8025/api/v1'

export const newEmail = () => `user-${crypto.randomUUID()}@example.com`

/** Waits for an email in Mailpit and returns the link inside it. */
export async function linkFromEmail(request: APIRequestContext, to: string, subject: string): Promise<string> {
  let link = ''
  await expect(async () => {
    const query = encodeURIComponent(`to:"${to}" subject:"${subject}"`)
    const found = (await (await request.get(`${MAILPIT}/search?query=${query}`)).json()) as {
      messages: { ID: string }[]
    }
    const id = found.messages[0]?.ID
    expect(id).toBeTruthy()
    const mail = (await (await request.get(`${MAILPIT}/message/${String(id)}`)).json()) as { Text: string }
    link = /http\S+/.exec(mail.Text)?.[0] ?? ''
    expect(link).toContain('#token=')
  }).toPass({ timeout: 15_000 })
  return link
}

export async function registerAndVerify(page: Page, email: string, password: string) {
  await page.goto('/register')
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(password)
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()

  await page.goto(await linkFromEmail(page.request, email, 'Verify your email'))
  await expect(page).toHaveURL(/verify-email$/) // The token has left the address bar.
  await page.getByRole('button', { name: 'Verify my email' }).click()
  await expect(page.getByRole('heading', { name: 'Your email is verified' })).toBeVisible()
}

export async function logIn(page: Page, email: string, password: string) {
  await page.goto('/login')
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(password)
  await page.getByRole('button', { name: 'Log in' }).click()
}

export async function deposit(page: Page, amount: string) {
  await page.goto('/wallet')
  await page.getByLabel('Amount in USDT').fill(amount)
  await page.getByRole('button', { name: 'Deposit' }).click()
  await expect(page.getByLabel('History').getByText(/^\+/).first()).toBeVisible()
}

/** Creates a verified user, logs in, and returns the email. */
export async function signUp(page: Page): Promise<string> {
  const email = newEmail()
  await registerAndVerify(page, email, 'a long password')
  await logIn(page, email, 'a long password')
  // Leaving the page earlier would interrupt the login.
  await expect(page.getByRole('heading', { name: 'Your account' })).toBeVisible()
  return email
}

/** Opens a page of a new user who has money. */
export async function newTrader(browser: Browser, amount: string): Promise<Page> {
  const page = await (await browser.newContext()).newPage()
  await signUp(page)
  await deposit(page, amount)
  return page
}

/** Opens the simulation control. Only a command on the server can make an admin. */
export async function newAdmin(browser: Browser): Promise<Page> {
  const page = await (await browser.newContext()).newPage()
  const email = await signUp(page)
  // Waiting without blocking, because another user may be busy in the same test.
  await new Promise<void>((resolve, reject) => {
    execFile('make', ['admin', `EMAIL=${email}`], { cwd: '..' }, (error) => {
      if (error) reject(error)
      else resolve()
    })
  })
  await page.goto('/admin')
  return page
}

type Candle = Record<'time' | 'open' | 'high' | 'low' | 'close' | 'volume' | 'buy_volume', string>

/**
 * Shows the newest candle of the exchange after five hours of invented ones. On
 * GitHub the exchange is only seconds old, so there is no history. With a real
 * one, a test could pass on a computer where the exchange has run for days, and
 * fail everywhere else.
 */
export async function withHistory(page: Page, symbol: string, waves = 0.003) {
  // The first test can even be faster than the first trade.
  let candles: Candle[] = []
  await expect(async () => {
    candles = await read<Candle[]>(page, `/markets/${symbol}/candles?interval=1m&limit=1`)
    expect(candles).toHaveLength(1)
  }).toPass({ timeout: 30_000 })
  const newest = candles[0] as Candle
  const digits = newest.open.split('.')[1]?.length ?? 0
  // Waves of 0.3% are calm. They end at the price of the real candle.
  const price = (ago: number) => Number(newest.open) * (1 + waves * Math.sin(ago / 9))
  const history = Array.from({ length: 300 }, (_, i): Candle => {
    const ago = 300 - i
    const [open, close] = [price(ago), price(ago - 1)]
    return {
      time: new Date(Date.parse(newest.time) - ago * 60_000).toISOString().replace('.000', ''),
      open: open.toFixed(digits), close: close.toFixed(digits),
      high: (Math.max(open, close) * 1.0004).toFixed(digits), low: (Math.min(open, close) * 0.9996).toFixed(digits),
      volume: '1.000', buy_volume: ago % 3 ? '0.600' : '0.300',
    }
  })
  await page.route(`**/markets/${symbol}/candles?interval=1m`, (route) => route.fulfill({ json: [...history, newest] }))
}

/** One half of the order form. */
export const orderSide = (page: Page, side: 'Buy' | 'Sell') => page.getByRole('group', { name: `${side} order` })

export async function changeLeverage(page: Page, leverage: string) {
  await page.getByRole('button', { name: /^Leverage \d+x$/ }).click()
  await page.getByRole('slider', { name: 'Leverage' }).fill(leverage)
  await page.getByRole('button', { name: 'Confirm' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByRole('button', { name: `Leverage ${leverage}x` })).toBeVisible()
}

/** Reads from the API with the login of the page. */
export async function read<T>(page: Page, path: string): Promise<T> {
  const response = await page.request.get(`/api/v1${path}`)
  expect(response.ok()).toBe(true)
  return (await response.json()) as T
}

/** Money as a whole number of millionths, because decimals would be inexact. */
export const micro = (text: string) => BigInt(text.replace('.', ''))

/** Without orders and positions, all money must be explained by the ledger. */
export async function expectExactLedger(page: Page) {
  await expect(async () => {
    const account = await read<{ available: string; in_orders: string; in_positions: string }>(page, '/account')
    const ledger = await read<{ items: { amount: string }[]; next: string | null }>(page, '/ledger')
    expect(ledger.next).toBeNull()
    expect(micro(account.in_orders) + micro(account.in_positions)).toBe(0n)
    expect(ledger.items.reduce((sum, entry) => sum + micro(entry.amount), 0n)).toBe(micro(account.available))
  }).toPass({ timeout: 10_000 }) // The ledger is saved a moment later.
}
