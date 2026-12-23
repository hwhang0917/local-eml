import { test, expect } from '@playwright/test'

// "Read as text": the words of a document as headings, paragraphs and tables,
// reachable and usable with the keyboard alone.
test.use({ viewport: { width: 1280, height: 900 }, locale: 'en' })

test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` })
  await context.addInitScript(() => {
    localStorage.setItem('locale', 'en')
    localStorage.setItem('tour-seen', 'true')
  })
})

const emailURL = (att: number) =>
  `${process.env.LAYOUT_BASE_URL}/email/${process.env.LAYOUT_DOCUMENT_EMAIL}?tab=attachments&att=${att}`

test('reads a PDF by page, and remembers the choice', async ({ page }) => {
  await page.goto(emailURL(0))
  const button = page.getByRole('button', { name: 'Read as text' })
  await expect(button).toHaveAttribute('aria-pressed', 'false')
  await expect(page.locator('iframe[title="lease.pdf"]')).toBeVisible()

  await button.focus()
  await page.keyboard.press('Enter')
  await expect(button).toHaveAttribute('aria-pressed', 'true')
  await expect(button).toBeFocused()
  await expect(page.locator('iframe[title="lease.pdf"]')).toHaveCount(0)
  await expect(page.getByRole('status').filter({ hasText: 'The text is ready.' })).toHaveCount(1)

  const region = page.getByRole('region', { name: 'Text of lease.pdf' })
  await expect(region.getByRole('heading', { level: 2 })).toHaveText(['Page 1', 'Page 2'])
  await expect(region.getByText('임대인과 임차인은 아래와 같이 계약을 체결한다.')).toHaveAttribute('lang', 'ko')

  // Tab goes straight into the text, where the arrows don't leave the email.
  await page.keyboard.press('Tab')
  await expect(region).toBeFocused()
  const url = page.url()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('ArrowLeft')
  expect(page.url()).toBe(url)

  await page.reload()
  await expect(region).toBeVisible()
})

test('reads a sheet as a table', async ({ page }) => {
  await page.goto(emailURL(1))
  await page.getByRole('button', { name: 'Read as text' }).click()
  const table = page.getByRole('table', { name: 'Sheet: Budget' })
  await expect(table.getByRole('row')).toHaveCount(2)
  await expect(table.getByRole('cell')).toHaveText(['Item', 'Cost', 'Rent', '1200'])
})

test('says so when a file cannot be read', async ({ page }) => {
  await page.goto(emailURL(2))
  await page.getByRole('button', { name: 'Read as text' }).click()
  await expect(page.getByRole('status').filter({ hasText: "couldn't be read" })).toBeVisible()
})

test('works in the preview window and fits it', async ({ page }) => {
  await page.goto(`${process.env.LAYOUT_BASE_URL}/attachments?q=lease.pdf`)
  await page.getByRole('button', { name: 'lease.pdf' }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Read as text' }).click()
  await expect(dialog.getByRole('region', { name: 'Text of lease.pdf' })).toBeVisible()
  const scrolls = await dialog.evaluate((d) => {
    const body = d.querySelector('header')!.nextElementSibling!
    return body.scrollHeight - body.clientHeight
  })
  expect(scrolls, 'the window itself should not scroll').toBeLessThanOrEqual(1)
})
