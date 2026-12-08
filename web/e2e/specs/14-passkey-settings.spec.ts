import { test, expect, Page, CDPSession } from '@playwright/test'
import { env } from '../helpers/env'
import { login, logout, deviceUser, devicePassword } from '../helpers/login'
import { ssh } from '../helpers/ssh'
import { settings, waitForLoading } from '../helpers/ui'
import { waitForFreshTotp } from '../helpers/totp'
import { shoot } from '../helpers/screenshot'

test.describe.configure({ mode: 'serial' })

const fullDomain = env('PLAYWRIGHT_FULL_DOMAIN')

let page: Page
let cdp: CDPSession
let authenticatorId = ''
let totpSecret = ''

test.beforeAll(async ({ browser }) => {
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] } })
  page = await context.newPage()
  cdp = await page.context().newCDPSession(page)
  await cdp.send('WebAuthn.enable')
  const authenticator = await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2',
      transport: 'internal',
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  })
  authenticatorId = authenticator.authenticatorId
})

test.afterAll(async () => {
  ssh('snap run platform.cli disable-2fa', { throw: false })
  ssh(`snap run platform.cli reset-totp ${deviceUser}`, { throw: false })
  await page.context().close()
})

test('enable 2FA', async ({}, testInfo) => {
  await login(page)
  await settings(page, 'twofactor', testInfo)
  await page.locator('#btn_enable_2fa').click()
  await expect(page.locator('#btn_disable_2fa')).toBeVisible({ timeout: 60_000 })
})

test('password sign in with 2FA goes to TOTP, not a passkey offer', async ({}, testInfo) => {
  await logout(page)
  await page.goto(`https://${fullDomain}`)
  await page.locator('#username-textfield').fill(deviceUser)
  await page.locator('#password-textfield').fill(devicePassword)
  await page.locator('#sign-in-button').click()
  await expect(page.locator('#totp_qr')).toBeVisible()
  await expect(page.getByTestId('passkey-offer')).toHaveCount(0)
  totpSecret = (await page.locator('#totp_secret').textContent())?.trim() ?? ''
  expect(totpSecret.length).toBeGreaterThan(0)
  const code = await waitForFreshTotp(totpSecret)
  await page.locator('#otp-input').fill(code)
  await page.locator('#verify-button').click()
  await expect(page.getByRole('heading', { name: 'Applications' })).toBeVisible()
  await waitForLoading(page)
  await shoot(page, testInfo, 'settings_2fa_logged_in')
})

test('add a passkey from settings while 2FA is enabled', async ({}, testInfo) => {
  await page.route('**/api/secondfactor/webauthn/credential/register', async route => {
    const request = route.request()
    if (request.method() !== 'POST') {
      return route.continue()
    }
    const credential = request.postDataJSON()
    delete credential.clientExtensionResults.credProps
    await route.continue({ postData: JSON.stringify(credential) })
  })
  await settings(page, 'passkeys', testInfo)
  await expect(page.getByTestId('passkeys-title')).toBeVisible()
  await expect(page.getByTestId('passkeys-empty')).toBeVisible()
  await shoot(page, testInfo, 'settings_passkeys_empty')
  await page.getByTestId('passkey-add').click()
  await page.waitForURL(/\/\/auth\./, { timeout: 15_000 }).catch(() => {})
  await page.waitForURL(url => !url.hostname.startsWith('auth.'), { timeout: 30_000 })
  await waitForLoading(page)
  await settings(page, 'passkeys', testInfo)
  await expect(page.getByTestId(/^passkey-name-/)).toHaveCount(1)
  await shoot(page, testInfo, 'settings_passkey_added')
  const credentials = await cdp.send('WebAuthn.getCredentials', { authenticatorId })
  expect(credentials.credentials.length).toBe(1)
  await page.getByTestId(/^passkey-remove-/).click()
  await page.getByTestId('btn_confirm').click()
  await expect(page.getByTestId('passkeys-empty')).toBeVisible()
  await page.unroute('**/api/secondfactor/webauthn/credential/register')
})
