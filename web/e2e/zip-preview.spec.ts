import { readFileSync } from 'node:fs'
import { test, expect, type Page } from '@playwright/test'

// Opening the files inside a zip attachment, from the email and from the
// Attachments page.
test.use({ viewport: { width: 1280, height: 900 }, locale: 'en' })

test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` })
  await context.addInitScript(() => {
    localStorage.setItem('locale', 'en')
    localStorage.setItem('tour-seen', 'true')
  })
})

async function openZip(page: Page) {
  await page.goto(`${process.env.LAYOUT_BASE_URL}/email/${process.env.LAYOUT_DOCUMENT_EMAIL}?tab=attachments&att=3`)
  const zip = page.getByTestId('zip-preview')
  await expect(zip.getByRole('table')).toBeVisible()
  return zip
}

test('opens files in place of the list, and goes back', async ({ page }) => {
  const zip = await openZip(page)

  const code = zip.getByRole('button', { name: 'src/hello.py' })
  await code.focus()
  await page.keyboard.press('Enter')
  await expect(zip.getByText('hello from the zip')).toBeVisible()
  const back = zip.getByRole('button', { name: 'Back to the file list' })
  await expect(back).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(code).toBeFocused()

  await zip.getByRole('button', { name: 'images/logo.svg' }).click()
  const img = zip.getByTestId('image-preview').locator('img')
  await expect(img).toBeVisible()
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0)
  await back.click()

  await zip.getByRole('button', { name: 'budget.xlsx' }).click()
  await expect(zip.getByRole('cell', { name: 'Rent' })).toBeVisible()
  await back.click()

  await zip.getByRole('button', { name: '계약/lease.pdf' }).click()
  await expect(zip.locator('iframe[title="lease.pdf"]')).toBeVisible()
  await zip.getByRole('button', { name: 'Read as text' }).click()
  await expect(zip.getByRole('region', { name: 'Text of lease.pdf' }).getByRole('heading', { name: 'Page 1' })).toBeVisible()
})

test('offers only what can be opened', async ({ page }) => {
  const zip = await openZip(page)
  const row = (name: string) => zip.getByRole('row').filter({ hasText: name })
  for (const [name, downloads] of [['secret.txt', 0], ['data.bin', 1], ['inner.zip', 1]] as const) {
    await expect(row(name).getByRole('button')).toHaveCount(0)
    await expect(row(name).getByRole('link', { name: `Download ${name}` })).toHaveCount(downloads)
  }
  const download = page.waitForEvent('download')
  await row('data.bin').getByRole('link').click()
  const file = await download
  expect(file.suggestedFilename()).toBe('data.bin')
  expect([...readFileSync(await file.path())]).toEqual([0, 1, 2])
})

test('opens a search match straight from the Attachments page', async ({ page }) => {
  await page.goto(`${process.env.LAYOUT_BASE_URL}/attachments?q=hello`)
  await page.getByRole('button', { name: 'src/hello.py' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('hello from the zip')).toBeVisible()
  await dialog.getByRole('button', { name: 'Back to the file list' }).click()
  await dialog.getByRole('button', { name: '계약/lease.pdf' }).click()
  await expect(dialog.locator('iframe[title="lease.pdf"]')).toBeVisible()
  const scrolls = await dialog.evaluate((d) => {
    const body = d.querySelector('header')!.nextElementSibling!
    return body.scrollHeight - body.clientHeight
  })
  expect(scrolls, 'the window itself should not scroll').toBeLessThanOrEqual(1)
})
