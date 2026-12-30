import { test, expect, type Locator, type Page } from '@playwright/test'

// A button that opens a menu or popover must not shrink while pressed: the
// popup is positioned from the button's box, so it would shake along with it.
test.use({ viewport: { width: 1280, height: 900 }, locale: 'en' })

test.beforeEach(async ({ context }) => {
  await context.setExtraHTTPHeaders({ Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` })
  await context.addInitScript(() => {
    localStorage.setItem('locale', 'en')
    localStorage.setItem('tour-seen', 'true')
  })
})

const go = (page: Page, path: string) => page.goto(process.env.LAYOUT_BASE_URL + path)

// Presses the trigger slowly and records, on every frame, where the popup is
// drawn. Returns the distinct positions: one means it never moved.
async function positionsWhilePressing(page: Page, trigger: Locator): Promise<string[]> {
  await trigger.hover()
  await page.evaluate(() => {
    const seen = new Set<string>()
    Object.assign(window, { popupSeen: seen })
    const look = () => {
      const popup = document.querySelector('[data-reka-popper-content-wrapper]')
      const r = popup?.getBoundingClientRect()
      // Until it is placed, the wrapper waits far above the page.
      if (r && r.width > 0 && r.bottom > 0) seen.add(`${r.x.toFixed(1)},${r.y.toFixed(1)}`)
      requestAnimationFrame(look)
    }
    look()
  })
  await page.mouse.down()
  await page.waitForTimeout(250)
  await page.mouse.up()
  await expect(page.locator('[data-reka-popper-content-wrapper]')).toBeVisible()
  await page.waitForTimeout(300)
  return page.evaluate(() => [...(window as unknown as { popupSeen: Set<string> }).popupSeen])
}

const TRIGGERS: [name: string, path: string, find: (page: Page) => Locator][] = [
  ['dropdown menu', '/', (p) => p.getByTestId('saved-searches')],
  ['row category menu', '/', (p) => p.locator('tbody').getByRole('button', { name: 'Set category' }).first()],
  ['date popover', '/', (p) => p.locator('[data-tour="dates"]')],
  ['search help popover', '/', (p) => p.getByTestId('search-help')],
  ['select', '/settings/general', (p) => p.getByRole('combobox').first()],
]

for (const [name, path, find] of TRIGGERS) {
  test(`${name} stays put while its button is pressed`, async ({ page }) => {
    await go(page, path)
    expect(await positionsWhilePressing(page, find(page))).toHaveLength(1)
  })
}

test('other buttons still shrink a little when pressed', async ({ page }) => {
  await go(page, '/settings/accessibility')
  const button = page.getByRole('button', { name: 'See all shortcuts' })
  await button.hover()
  await page.mouse.down()
  await expect(button).toHaveCSS('transform', 'matrix(0.96, 0, 0, 0.96, 0, 0)')
  await page.mouse.up()
})
