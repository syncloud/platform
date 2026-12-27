import { test, expect, Page, TestInfo } from '@playwright/test'
import { env } from '../helpers/env'
import { addHostAlias } from '../helpers/hosts'
import { deviceHost } from '../helpers/ssh'
import { login, deviceUser, devicePassword } from '../helpers/login'
import { menu, waitForLoading, defocus } from '../helpers/ui'
import { shoot } from '../helpers/screenshot'

test.describe.configure({ mode: 'serial' })

const fullDomain = env('PLAYWRIGHT_FULL_DOMAIN')

let page: Page

test.beforeAll(async ({ browser }) => {
  page = await browser.newPage()
  await login(page)
})

test.afterAll(async () => {
  await page.close()
})

async function openDefaultApp(testInfo: TestInfo) {
  await menu(page, 'settings', testInfo)
  await page.getByTestId('nav-defaultapp').click()
  await waitForLoading(page)
  await expect(page.getByTestId('defaultapp-title')).toBeVisible()
}

test('default app is none', async ({}, testInfo) => {
  await openDefaultApp(testInfo)
  await expect(page.getByTestId('defaultapp-url')).toHaveText(`https://www.${fullDomain}`)
  await expect(page.getByTestId('defaultapp-option-none')).toHaveAttribute('aria-checked', 'true')
  await expect(page.getByTestId('defaultapp-option-testapp')).toHaveAttribute('aria-checked', 'false')
  await defocus(page)
  await shoot(page, testInfo, 'settings_default_app')
})

test('choose testapp as the default app', async ({}, testInfo) => {
  await openDefaultApp(testInfo)
  await page.getByTestId('defaultapp-option-testapp').click()
  await waitForLoading(page)
  await expect(page.getByTestId('defaultapp-option-testapp')).toHaveAttribute('aria-checked', 'true')
  await expect(page.getByTestId('defaultapp-option-none')).toHaveAttribute('aria-checked', 'false')
  await defocus(page)
  await shoot(page, testInfo, 'settings_default_app_testapp')
})

test('www opens the default app', async ({}, testInfo) => {
  await addHostAlias('www', deviceHost, fullDomain)
  await page.goto(`https://www.${fullDomain}/`)
  await page.locator('#username-textfield').fill(deviceUser)
  await page.locator('#password-textfield').fill(devicePassword)
  await defocus(page)
  await page.locator('#sign-in-button').click()
  await expect(page.locator('body')).toContainText('session protected page')
  expect(new URL(page.url()).hostname).toBe(`www.${fullDomain}`)
  await shoot(page, testInfo, 'default_app_www')
})

test('choose none as the default app', async ({}, testInfo) => {
  await page.goto('/')
  await waitForLoading(page)
  await openDefaultApp(testInfo)
  await page.getByTestId('defaultapp-option-none').click()
  await waitForLoading(page)
  await expect(page.getByTestId('defaultapp-option-none')).toHaveAttribute('aria-checked', 'true')
  await expect(page.getByTestId('defaultapp-option-testapp')).toHaveAttribute('aria-checked', 'false')
})
