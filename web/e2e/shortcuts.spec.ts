import { test, expect, type Page } from '@playwright/test'

// Settings → Accessibility → Single-key shortcuts (WCAG 2.1.4): turned off, no
// letter, digit or symbol acts on its own; arrows, Esc and Ctrl keys still do.
test.use({ viewport: { width: 1280, height: 900 }, locale: 'en' })

test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` })
  await context.addInitScript(() => {
    localStorage.setItem('locale', 'en')
    localStorage.setItem('tour-seen', 'true')
  })
})

const go = (page: Page, path: string) => page.goto(process.env.LAYOUT_BASE_URL + path)
const turnOff = (page: Page) =>
  page.addInitScript(() => localStorage.setItem('settings-single-key-shortcuts', 'false'))
const help = (page: Page) => page.getByTestId('shortcuts-help')
const focusInMain = (page: Page) =>
  page.evaluate(() => !!document.activeElement?.closest('tbody'))

test('the switch turns ? off, and the list stays reachable from Settings', async ({ page }) => {
  await go(page, '/settings/accessibility')
  const box = page.getByRole('checkbox', { name: 'Single-key shortcuts' })
  await expect(box).toBeChecked()
  await page.keyboard.press('?')
  await expect(help(page)).toBeVisible()
  await expect(help(page)).toContainText('j / k')
  await page.keyboard.press('Escape')
  await expect(help(page)).toBeHidden()

  await box.uncheck()
  await box.blur()
  await page.keyboard.press('?')
  await expect(help(page)).toBeHidden()
  await page.getByRole('button', { name: 'See all shortcuts' }).click()
  await expect(help(page)).toBeVisible()
  await expect(help(page)).not.toContainText('j / k')
  await expect(help(page)).toContainText('Single-key shortcuts are off')

  await page.reload()
  await expect(box).not.toBeChecked()
})

test('in the library j, x and / work, and stop when turned off', async ({ page }) => {
  const checked = page.locator('tbody input[type=checkbox]:checked')
  await go(page, '/')
  await expect(page.locator('tbody a').first()).toBeVisible()
  await page.keyboard.press('j')
  expect(await focusInMain(page)).toBe(true)
  await page.keyboard.press('x')
  await expect(checked).toHaveCount(1)
  await page.keyboard.press('/')
  await expect(page.locator('input:focus')).toHaveCount(1)

  await turnOff(page)
  await page.reload()
  await expect(page.locator('tbody a').first()).toBeVisible()
  await page.keyboard.press('j')
  expect(await focusInMain(page)).toBe(false)
  await page.locator('tbody a').first().focus()
  await page.keyboard.press('x')
  await page.keyboard.press('Shift+X')
  await page.keyboard.press('/')
  await expect(checked).toHaveCount(0)
  await expect(page.locator('input:focus')).toHaveCount(0)
})

test('in folder view the arrows still move when j is off', async ({ page }) => {
  await turnOff(page)
  await page.addInitScript(() => localStorage.setItem('settings-mail-layout', 'folders'))
  await go(page, '/')
  await expect(page.locator('[data-sha]').first()).toBeVisible()
  const before = page.url()
  await page.keyboard.press('j')
  await page.waitForTimeout(200)
  expect(page.url()).toBe(before)
  await page.keyboard.press('ArrowDown')
  await expect.poll(() => page.url()).not.toBe(before)
})

test('in the viewer u stops and Esc still goes back', async ({ page }) => {
  await turnOff(page)
  const path = `/email/${process.env.LAYOUT_EMAIL}`
  await go(page, path)
  await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible()
  await page.keyboard.press('u')
  await page.waitForTimeout(200)
  expect(page.url()).toContain(path)
  await page.keyboard.press('Escape')
  await expect.poll(() => page.url()).not.toContain('/email/')
})

test('previews ignore f and +, and their tooltips stop naming keys', async ({ page }) => {
  await turnOff(page)
  await go(page, '/attachments')
  await page.getByText('logo.svg').first().click()
  const dialog = page.getByRole('dialog')
  const percent = dialog.getByTestId('image-zoom')
  await expect(dialog.getByTestId('image-preview').locator('img')).toBeVisible()
  const fit = await percent.textContent()
  await page.keyboard.press('+')
  await page.keyboard.press('f')
  await expect(percent).toHaveText(fit!)
  await expect(dialog.getByRole('button', { name: 'Full screen', exact: true })).toHaveAttribute('title', 'Full screen')
  await expect(dialog.getByRole('button', { name: 'Zoom in' })).toHaveAttribute('title', 'Zoom in')
})
