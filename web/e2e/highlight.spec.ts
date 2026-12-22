import { test, expect } from '@playwright/test'

// The Attachments page marks what the filters matched: the file name filter in
// the attachment's own name (not only in files listed under a zip), and the
// sender filter in the sender.
for (const width of [1280, 480]) {
  test(`attachments: filters are highlighted at ${width}px`, async ({ browser }) => {
    const context = await browser.newContext({
      baseURL: process.env.LAYOUT_BASE_URL,
      extraHTTPHeaders: { Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` },
      viewport: { width, height: 800 },
      locale: 'en',
    })
    await context.addInitScript(() => {
      localStorage.setItem('locale', 'en')
      localStorage.setItem('tour-seen', 'true')
    })
    const page = await context.newPage()

    await page.goto('/attachments?q=NOTES')
    const name = page.getByRole('button', { name: 'notes.md' }).first()
    await expect(name).toBeVisible()
    await expect(name.locator('mark')).toHaveText('notes')

    await page.goto('/attachments?sender=park')
    const sender = page.getByTestId('contact-link').first()
    await expect(sender).toHaveText('Jamie Park')
    await expect(sender.locator('mark')).toHaveText('Park')
    await expect(page.getByRole('row').locator('button mark')).toHaveCount(0)

    await context.close()
  })
}
