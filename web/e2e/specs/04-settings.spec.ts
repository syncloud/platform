import { test, expect, Page } from '@playwright/test'
import { login } from '../helpers/login'
import { menu, settings, clickElSelect } from '../helpers/ui'
import { ssh } from '../helpers/ssh'
import { shoot } from '../helpers/screenshot'

test.describe.configure({ mode: 'serial' })

const sendLogsTimeout = 60000

let page: Page

test.beforeAll(async ({ browser }) => {
  page = await browser.newPage()
  await login(page)
})

test.afterAll(async () => {
  await page.close()
})

test('settings root', async ({}, testInfo) => {
  await menu(page, 'settings', testInfo)
  await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible()
  await shoot(page, testInfo, 'settings')
})

test('settings activation', async ({}, testInfo) => {
  await settings(page, 'activation', testInfo)
  await expect(page.getByRole('heading', { name: 'Activation' })).toBeVisible()
  await shoot(page, testInfo, 'settings_activation')
})

test('settings access', async ({}, testInfo) => {
  await settings(page, 'access', testInfo)
  await expect(page.getByTestId('ipv4-section')).toBeVisible()
  await page.getByTestId('ipv4-mode-public').click()
  await shoot(page, testInfo, 'settings_access')
})

test('settings network', async ({}, testInfo) => {
  await settings(page, 'network', testInfo)
  await expect(page.getByRole('heading', { name: 'Network' })).toBeVisible()
  await shoot(page, testInfo, 'settings_network_unstable')
})

test('settings storage', async ({}, testInfo) => {
  await settings(page, 'storage', testInfo)
  await expect(page.getByRole('heading', { name: 'Storage' })).toBeVisible()
  await expect(page.locator('#btn_save')).toBeVisible()
  await shoot(page, testInfo, 'settings_storage_unstable')
})

test('settings updates', async ({}, testInfo) => {
  await settings(page, 'updates', testInfo)
  await expect(page.getByRole('heading', { name: 'Updates' })).toBeVisible()
  const prettyName = ssh('. /etc/os-release && echo $PRETTY_NAME').trim()
  await expect(page.getByTestId('updates-os-name')).toHaveText(prettyName)
  if (prettyName.includes('(buster)')) {
    await expect(page.getByTestId('updates-os-not-yet')).toContainText('Debian GNU/Linux 12 (bookworm)')
    await expect(page.getByTestId('updates-os-upgrade')).toHaveCount(0)
  } else {
    await expect(page.getByTestId('updates-os-upgrade')).toHaveCount(0)
  }
  await shoot(page, testInfo, 'settings_updates_unstable')
})

test('settings internal memory', async ({}, testInfo) => {
  await settings(page, 'internalmemory', testInfo)
  await expect(page.getByRole('heading', { name: 'Internal Memory' })).toBeVisible()
  await shoot(page, testInfo, 'settings_internal_memory')
})

test('settings support', async ({}, testInfo) => {
  await settings(page, 'support', testInfo)
  await expect(page.getByTestId('support-title')).toBeVisible()
  await expect(page.getByTestId('support-hint')).toContainText('only to you')
  await shoot(page, testInfo, 'settings_support')
})

test('settings support send logs with a copy to support', async ({}, testInfo) => {
  await page.getByTestId('support-include').click()
  await expect(page.getByTestId('support-hint')).toContainText('Syncloud support')
  const sent = page.waitForResponse(response => new URL(response.url()).pathname === '/rest/logs/send', { timeout: sendLogsTimeout })
  await page.getByTestId('support-send').click()
  expect((await sent).status()).toBe(200)
  await expect(page.getByTestId('support-sent')).toContainText('Logs sent to your email and to Syncloud support.')
  await shoot(page, testInfo, 'settings_support_sent')
})

test('settings backup', async ({}, testInfo) => {
  await settings(page, 'backup', testInfo)
  await expect(page.getByRole('heading', { name: 'Backup' })).toBeVisible()
  await shoot(page, testInfo, 'settings_backup_unstable')
  await expect(page.locator('.el-notification__title')).toHaveCount(0)
  await clickElSelect(page, 'auto')
  await page.locator('#auto-backup').click()
  await clickElSelect(page, 'auto-day')
  await page.locator('#auto-day-monday').click()
  await clickElSelect(page, 'auto-hour')
  await page.locator('#auto-hour-1').click()
  await page.locator('#save').click()
  await shoot(page, testInfo, 'settings_backup_saved_unstable')
  await expect(page.locator('.el-notification__title')).toHaveCount(0)
})

test('settings certificate', async ({}, testInfo) => {
  await settings(page, 'certificate', testInfo)
  await expect(page.getByRole('heading', { name: 'Certificate' })).toBeVisible()
  await shoot(page, testInfo, 'settings_certificate')
})

test('settings locale', async ({}, testInfo) => {
  await settings(page, 'locale', testInfo)
  await expect(page.getByRole('heading', { name: 'Locale' })).toBeVisible()
  await shoot(page, testInfo, 'settings_locale_unstable')
  const baseline = await page.locator('#current_time').textContent()
  await clickElSelect(page, 'settings_timezone')
  await page.keyboard.type('Asia/Tokyo')
  await expect(page.locator('#settings_tz_Asia_Tokyo')).toBeVisible({ timeout: 30_000 })
  await page.locator('#settings_tz_Asia_Tokyo').click()
  const saved = page.waitForResponse(r => r.url().includes('/rest/timezone') && r.request().method() === 'POST')
  await page.locator('#btn_save_timezone').click()
  await saved
  const tz = ssh('timedatectl show --property=Timezone --value').trim()
  expect(tz).toBe('Asia/Tokyo')
  await expect
    .poll(async () => await page.locator('#current_time').textContent(), { timeout: 30_000 })
    .not.toBe(baseline)
  await shoot(page, testInfo, 'settings_locale_tokyo_unstable')
})
