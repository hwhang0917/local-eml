import { test, expect, type Page } from '@playwright/test'

// The delete dialog's "Don't bring back on sync or import" box. The delete
// itself is faked: every spec shares one seeded library.
test.use({ viewport: { width: 1280, height: 900 }, locale: 'en' })

test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` })
  await context.addInitScript(() => {
    localStorage.setItem('locale', 'en')
    localStorage.setItem('tour-seen', 'true')
  })
})

async function fakeDelete(page: Page) {
  const sent: Record<string, unknown>[] = []
  await page.route('**/api/emails/bulk', (r) => {
    sent.push(r.request().postDataJSON())
    return r.fulfill({ status: 200, contentType: 'application/json', body: '{"affected":1}' })
  })
  return sent
}

test('the viewer sends the choice, and starts unticked every time', async ({ page }) => {
  const sent = await fakeDelete(page)
  await page.goto(`${process.env.LAYOUT_BASE_URL}/email/${process.env.LAYOUT_EMAIL}`)
  const dialog = page.getByRole('alertdialog')
  const box = dialog.getByRole('checkbox', { name: "Don't bring back" })

  await page.getByTestId('viewer-delete').click()
  await expect(box).not.toBeChecked()
  await expect(dialog).toContainText('metadata')
  await box.check()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  expect(sent).toEqual([])

  await page.getByTestId('viewer-delete').click()
  await expect(box).not.toBeChecked()
  await box.check()
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect.poll(() => sent.length).toBe(1)
  expect(sent[0]).toMatchObject({ action: 'delete', sha256s: [process.env.LAYOUT_EMAIL], block: true })
})

for (const layout of ['list', 'folders']) {
  test(`deleting a selection sends the choice (${layout})`, async ({ page }) => {
    const sent = await fakeDelete(page)
    await page.addInitScript((l) => localStorage.setItem('settings-mail-layout', l), layout)
    await page.goto(process.env.LAYOUT_BASE_URL + '/')
    if (layout === 'folders') await page.getByTestId('folder-view').waitFor()
    const dialog = page.getByRole('alertdialog')
    for (const block of [false, true]) {
      await page.getByRole('checkbox', { name: /^Select (?!all)/ }).first().check()
      await page.getByRole('button', { name: 'Delete', exact: true }).click()
      if (block) await dialog.getByRole('checkbox').check()
      await dialog.getByRole('button', { name: 'Delete' }).click()
      await expect(dialog).toBeHidden()
      await expect.poll(() => sent.length).toBe(block ? 2 : 1)
      expect(sent.at(-1)).toMatchObject({ action: 'delete', block })
    }
  })
}
