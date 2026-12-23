import { test, expect } from '@playwright/test'

// The reading and keyboard settings moved from Settings → General to their own
// page; General keeps a link for people who look in the old place.
test.use({ viewport: { width: 1280, height: 900 }, locale: 'en' })

test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` })
  await context.addInitScript(() => {
    localStorage.setItem('locale', 'en')
    localStorage.setItem('tour-seen', 'true')
  })
})

test('General links to Accessibility, where the settings work', async ({ page }) => {
  await page.goto(process.env.LAYOUT_BASE_URL + '/settings/general')
  await expect(page.getByRole('radiogroup', { name: 'Theme' })).toBeVisible()
  await expect(page.getByRole('radiogroup', { name: 'Text size' })).toHaveCount(0)
  await page.getByTestId('accessibility-note').getByRole('link', { name: 'Accessibility' }).click()
  await expect(page).toHaveURL(/\/settings\/accessibility$/)

  for (const name of ['Text size', 'Font', 'Spacing', 'Colour vision']) {
    await expect(page.getByRole('radiogroup', { name })).toBeVisible()
  }
  await expect(page.getByRole('checkbox', { name: 'Single-key shortcuts' })).toBeChecked()

  const wide = page.getByRole('radio', { name: 'Wide' })
  await wide.click()
  await expect(wide).toBeChecked()
  await expect(page.locator('html')).toHaveAttribute('data-spacing', 'wide')
})
