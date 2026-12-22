import { Page, expect } from '@playwright/test'
import { env } from './env'
import { waitForLoading } from './ui'

const deviceUser = env('PLAYWRIGHT_DEVICE_USER')
const devicePassword = env('PLAYWRIGHT_DEVICE_PASSWORD')

export { deviceUser, devicePassword, waitForLoading }

const loginAttempts = 2
const formTimeout = 5000
const firstFactorTimeout = 10000
const applicationsTimeout = 30000
const servingTimeout = 60000
const servingPoll = 1000
const fullDomain = env('PLAYWRIGHT_FULL_DOMAIN')

export async function waitForServing(page: Page) {
  const deadline = Date.now() + servingTimeout
  while (Date.now() < deadline) {
    const status = await page.request
      .get(`https://auth.${fullDomain}/`, { failOnStatusCode: false })
      .then(r => r.status())
      .catch(() => 0)
    if (status > 0 && status < 500) {
      return
    }
    await page.waitForTimeout(servingPoll)
  }
}

async function gotoWhenServing(page: Page): Promise<boolean> {
  await waitForServing(page)
  const session = page
    .waitForResponse(response => new URL(response.url()).pathname === '/rest/user', { timeout: formTimeout })
    .then(response => response.ok())
    .catch(() => false)
  await page.goto('/')
  return session
}

export async function login(page: Page, opts: { user?: string; password?: string } = {}) {
  const applications = page.getByRole('heading', { name: 'Applications' })
  const username = page.locator('#username-textfield')
  for (let attempt = 1; attempt <= loginAttempts; attempt++) {
    const last = attempt === loginAttempts
    if (await gotoWhenServing(page)) {
      await expect(applications).toBeVisible({ timeout: applicationsTimeout })
      break
    }
    try {
      await expect(username).toBeVisible({ timeout: formTimeout })
    } catch (e) {
      if (last) {
        throw e
      }
      continue
    }
    const firstFactor = page
      .waitForResponse(response => response.url().includes('/api/firstfactor'), { timeout: firstFactorTimeout })
      .catch(() => null)
    await username.fill(opts.user ?? deviceUser)
    await page.locator('#password-textfield').fill(opts.password ?? devicePassword)
    await page.locator('#sign-in-button').click()
    const response = await firstFactor
    if (!last && response !== null && response.status() >= 500) {
      continue
    }
    await expect(applications).toBeVisible({ timeout: applicationsTimeout })
    break
  }
  await waitForLoading(page)
}

export async function logout(page: Page) {
  const url = `https://${fullDomain}/rest/logout`
  await waitForServing(page)
  const loggedOut = page.waitForResponse(response => response.url().endsWith('/api/logout'))
  await page.goto(url)
  await loggedOut
  await expect(page.locator('#username-textfield')).toBeVisible({ timeout: applicationsTimeout })
}
