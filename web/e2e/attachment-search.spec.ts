import { test, expect, type Page } from '@playwright/test'

// The Attachments page keeps its whole filter in the search box, and the
// controls beside it write into the box and read it back.
async function open(browser: import('@playwright/test').Browser, path: string): Promise<Page> {
  const context = await browser.newContext({
    baseURL: process.env.LAYOUT_BASE_URL,
    extraHTTPHeaders: { Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` },
    viewport: { width: 1280, height: 800 },
    locale: 'en',
  })
  await context.addInitScript(() => {
    localStorage.setItem('locale', 'en')
    localStorage.setItem('tour-seen', 'true')
  })
  const page = await context.newPage()
  await page.goto(path)
  return page
}

const search = (page: Page) => page.getByRole('searchbox', { name: 'Search files, even inside zips…' })
const sender = (page: Page) => page.getByRole('searchbox', { name: 'Filter by sender' })
const kind = (page: Page) => page.getByRole('combobox', { name: 'File type' })

test('attachments: ext: lists only those extensions', async ({ browser }) => {
  const page = await open(browser, '/attachments')
  await search(page).fill('ext:md,xlsx')
  await expect(page).toHaveURL(/q=ext:md,xlsx/)
  await expect(page.getByRole('button', { name: 'notes.md' }).first()).toBeVisible()
  await expect(page.getByRole('button', { name: '見積書_第3版.xlsx' }).first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'quarterly-report-final.pdf' })).toHaveCount(0)
})

test('attachments: the controls write into the search box and follow it', async ({ browser }) => {
  const page = await open(browser, '/attachments')
  await search(page).fill('notes')
  // Straight after typing, before the box has reached the URL.
  await kind(page).click()
  await page.getByRole('option', { name: /^Document/ }).click()
  await expect(search(page)).toHaveValue('notes type:document')
  await sender(page).fill('Jamie Park')
  await expect(search(page)).toHaveValue('notes type:document from:"Jamie Park"')
  await expect(page.getByTestId('contact-link').first()).toHaveText('Jamie Park')

  await search(page).fill('type:pdf,image from:park')
  await expect(kind(page)).toHaveText('PDF, Image')
  await expect(sender(page)).toHaveValue('park')
  await kind(page).click()
  await page.getByRole('option', { name: /^All types/ }).click()
  await expect(search(page)).toHaveValue('from:park')

  await page.getByRole('button', { name: 'Reset' }).click()
  await expect(search(page)).toHaveValue('')
  await expect(sender(page)).toHaveValue('')
  await page.waitForTimeout(400) // no late typing timer brings a filter back
  await expect(page).toHaveURL(/\/attachments$/)
})

test('attachments: old links become filters in the box', async ({ browser }) => {
  const page = await open(browser, '/attachments?sender=park&kind=pdf&from=2026-01-01&sort=size')
  await expect(search(page)).toHaveValue('from:park type:pdf after:2026-01-01')
  await expect(page).toHaveURL(/sort=size/)
  await expect(page).not.toHaveURL(/kind=/)
  // A link whose only filter means nothing still lists everything.
  await page.goto('/attachments?kind=bogus')
  await expect(page.getByRole('button', { name: 'notes.md' }).first()).toBeVisible()
})

test('attachments: the filter list adds a filter', async ({ browser }) => {
  const page = await open(browser, '/attachments')
  await page.getByTestId('search-help').click()
  await page.getByRole('button', { name: /^ext:pdf,xls/ }).click()
  await expect(search(page)).toHaveValue('ext:')
  await expect(search(page)).toBeFocused()
})
