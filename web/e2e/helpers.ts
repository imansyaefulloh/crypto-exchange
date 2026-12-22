import { expect, type APIRequestContext, type Page } from '@playwright/test'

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

/** Reads the current mark price of the open market, for example 3012.34. */
export async function markPrice(page: Page): Promise<number> {
  const price = page.locator('dt', { hasText: 'Mark price' }).locator('+ dd')
  await expect(price).toHaveText(/\d/)
  return Number((await price.innerText()).replaceAll(',', ''))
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
