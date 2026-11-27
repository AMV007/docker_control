import { readFileSync } from 'node:fs'

import { test, expect, type Page } from '@playwright/test'

const PASSWORD = 'dockup-demo-password'
const DEMO_BANNER = 'Demo mode — the fake Docker engine is active. Changes do not affect real containers.'

function setupToken(): string {
  return readFileSync('../build/e2e/setup.token', 'utf8').trim()
}

test.describe.configure({ mode: 'serial' })

async function loginByApi(page: Page) {
  const response = await page.context().request.post('/api/login', {
    data: { password: PASSWORD },
    headers: { 'X-DockUp-Request': '1' },
  })
  if (!response.ok()) {
    throw new Error(`API login failed: ${response.status()} ${await response.text()}`)
  }
}

async function openContainers(page: Page) {
  await loginByApi(page)
  await page.goto('/containers')
  await expect(page.getByRole('heading', { name: 'Containers', level: 1 })).toBeVisible()
}

function containerRow(page: Page, name: string) {
  return page.getByRole('row').filter({ hasText: name })
}

function statValue(page: Page, label: string) {
  return page
    .getByRole('region', { name: 'Container summary' })
    .getByText(label, { exact: true })
    .locator('..')
    .locator('.du-stat__value')
}

async function finishRun(page: Page) {
  const drawer = page.getByLabel('Run progress')
  await expect(drawer).toBeVisible()
  await expect(drawer.getByText('Finished', { exact: true })).toBeVisible()
  const close = drawer.getByRole('button', { name: 'Close' })
  await expect(close).toBeEnabled()
  return drawer
}

test('creates the admin password and signs in', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL(/\/setup$/)
  await expect(page.getByRole('heading', { name: 'Create your admin password' })).toBeVisible()
  await expect(page.getByText('Demo mode', { exact: true })).toBeVisible()

  await page.getByLabel('Setup token').fill(setupToken())
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByLabel('Confirm password').fill(PASSWORD)
  await page.getByRole('button', { name: 'Create password' }).click()

  await expect(page).toHaveURL(/\/containers$/)
  await expect(page.getByText(DEMO_BANNER, { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Open details for storefront-web' })).toBeVisible()

  await page.getByRole('button', { name: 'Admin account menu' }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login(\?|$)/)

  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(/\/containers$/)
  await expect(page.getByText(DEMO_BANNER, { exact: true })).toBeVisible()
})

test.describe('seeded demo application', () => {
  test.beforeEach(async ({ page }) => {
    await openContainers(page)
  })

  test('lists the seeded fleet and toggles a policy', async ({ page }) => {
    await expect(page.getByText(DEMO_BANNER, { exact: true })).toBeVisible()
    await expect(statValue(page, 'Containers')).toHaveText('5')
    await expect(statValue(page, 'Auto-update on')).toHaveText('3')
    await expect(statValue(page, 'Updates available')).toHaveText('2')
    await expect(statValue(page, 'Problems')).toHaveText('1')
    await expect(page.getByRole('button', { name: 'Open details for storefront-api' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Open details for worker' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Retry check mailer' })).toBeVisible()

    const dbToggle = containerRow(page, 'storefront-db').getByRole('switch', {
      name: 'Auto-update for storefront-db',
    })
    await expect(dbToggle).not.toBeChecked()
    await dbToggle.click()
    await expect(page.getByText('Auto-update enabled', { exact: true })).toBeVisible()
    await expect(dbToggle).toBeChecked()
    await expect(statValue(page, 'Auto-update on')).toHaveText('4')

    await dbToggle.click()
    await expect(page.getByText('Auto-update disabled', { exact: true })).toBeVisible()
    await expect(dbToggle).not.toBeChecked()
    await expect(statValue(page, 'Auto-update on')).toHaveText('3')

    await page.getByRole('button', { name: /^Updates/ }).click()
    await expect(page.getByRole('button', { name: 'Open details for storefront-web' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Open details for worker' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Open details for storefront-api' })).toHaveCount(0)
    await page.getByRole('button', { name: /^All/ }).click()
  })

  test('checks all enabled containers', async ({ page }) => {
    await page.getByRole('button', { name: 'Check now' }).click()
    const drawer = await finishRun(page)
    await expect(drawer.getByText('3 checked · 2 outdated · 1 current')).toBeVisible()
    await expect(drawer.getByText('Up to date', { exact: true })).toBeVisible()
    await drawer.getByRole('button', { name: 'Close' }).click()
    await expect(page.getByText('Completed', { exact: true })).toBeVisible()
  })

  test('updates an outdated container', async ({ page }) => {
    await containerRow(page, 'storefront-web').getByRole('button', { name: 'Update storefront-web' }).click()
    await expect(page.getByRole('heading', { name: 'Update storefront-web?' })).toBeVisible()
    await page.getByRole('dialog').getByRole('button', { name: 'Update container' }).click()

    const drawer = await finishRun(page)
    await expect(drawer.getByText('1 updated')).toBeVisible()
    await drawer.getByRole('button', { name: 'Close' }).click()

    const row = containerRow(page, 'storefront-web')
    await expect(row.getByText('Up to date', { exact: true })).toBeVisible()
    await expect(row.locator('[data-label="Last update"]')).not.toHaveText('Never')
    await expect(statValue(page, 'Updates available')).toHaveText('1')
  })

  test('rolls back an unhealthy update', async ({ page }) => {
    await containerRow(page, 'worker').getByRole('button', { name: 'Update worker' }).click()
    await expect(page.getByRole('heading', { name: 'Update worker?' })).toBeVisible()
    await page.getByRole('dialog').getByRole('button', { name: 'Update container' }).click()

    const drawer = await finishRun(page)
    await expect(drawer.getByText('1 rolled back')).toBeVisible()
    await expect(drawer.getByText('Rolled back', { exact: true })).toBeVisible()
    await drawer.getByRole('button', { name: 'Close' }).click()

    const row = containerRow(page, 'worker')
    await expect(row.getByText('Update available', { exact: true })).toBeVisible()
    await expect(row.getByText('Health: healthy', { exact: true })).toBeVisible()
  })

  test('shows update history and details', async ({ page }) => {
    await page.getByRole('link', { name: 'History' }).click()
    await expect(page.getByRole('heading', { name: 'History', level: 1 })).toBeVisible()

    const success = containerRow(page, 'storefront-web')
    await expect(success.getByText('Success', { exact: true })).toBeVisible()
    const rolledBack = containerRow(page, 'worker')
    await expect(rolledBack.getByText('Rolled back', { exact: true })).toBeVisible()

    await page
      .locator('.du-history-filter', { hasText: 'Status' })
      .locator('select')
      .selectOption('rolled_back')
    await expect(containerRow(page, 'worker')).toBeVisible()
    await expect(page.getByText('1–1 of 1')).toBeVisible()

    await page.getByRole('button', { name: /Open update .* for worker/ }).click()
    const detail = page.getByRole('dialog')
    await expect(detail.getByRole('heading', { name: /^Update #/ })).toBeVisible()
    await expect(detail.getByText('worker', { exact: true })).toBeVisible()
    await expect(detail.getByText('Rolled back', { exact: true })).toBeVisible()
    await detail.getByRole('button', { name: 'Close', exact: true }).click()
  })

  test('saves settings and switches themes', async ({ page }) => {
    await page.getByRole('link', { name: 'Settings' }).click()
    await expect(page.getByRole('heading', { name: 'Settings', level: 1 })).toBeVisible()
    await expect(page.getByLabel('Daily time')).toHaveValue('03:00')

    await page.getByLabel('Daily time').fill('04:30')
    await expect(page.getByText('Unsaved changes', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Save changes' }).click()
    await expect(page.getByText('Settings saved', { exact: true })).toBeVisible()
    await expect(page.getByText('All changes saved', { exact: true })).toBeVisible()

    await page.getByRole('tab', { name: 'About' }).click()
    await expect(page.getByRole('heading', { name: 'About DockUp' })).toBeVisible()
    await expect(page.getByText('Demo mode', { exact: true })).toBeVisible()

    const theme = page.getByRole('button', { name: /^Theme:/ })
    await theme.click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    await theme.click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    await theme.click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  })

  test('uses responsive cards without horizontal overflow on mobile', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 800 })
    await page.goto('/containers')
    await expect(page.getByRole('heading', { name: 'Containers', level: 1 })).toBeVisible()
    await expect(page.getByText(DEMO_BANNER, { exact: true })).toBeVisible()

    const row = containerRow(page, 'storefront-web')
    await expect(row).toBeVisible()
    expect(await row.evaluate((element) => getComputedStyle(element).display)).toBe('block')
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth),
    ).toBe(true)

    const theme = page.getByRole('button', { name: /^Theme:/ })
    await theme.click()
    await theme.click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth),
    ).toBe(true)

    await page.getByRole('button', { name: 'Open details for storefront-web' }).click()
    const details = page.getByRole('dialog')
    await expect(details.getByRole('heading', { name: 'storefront-web' })).toBeVisible()
    await expect(details.locator('.du-details__image')).toHaveText('ghcr.io/acme/storefront:latest')
    await details.getByRole('button', { name: 'Close', exact: true }).click()
  })
})
