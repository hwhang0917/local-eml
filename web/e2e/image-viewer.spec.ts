import { createServer, type Server } from 'node:http'
import { test, expect, type Locator, type Page } from '@playwright/test'
import { TRAP_PORT } from './seed'

// The image viewer: zoom, move, turn, background, and that a hostile SVG is
// drawn without running or loading anything.
test.describe.configure({ mode: 'default' })
test.use({ viewport: { width: 1280, height: 900 }, locale: 'en' })

const SVG = 0
const UNLABELLED_SVG = 1
const PNG = 2
const HEIC = 3

let trapServer: Server
const trapped: string[] = []
test.beforeAll(async () => {
  trapServer = createServer((req, res) => {
    trapped.push(req.url ?? '')
    res.setHeader('Access-Control-Allow-Origin', '*')
    res.end()
  })
  await new Promise<void>((ok, fail) => {
    trapServer.on('error', fail)
    trapServer.listen(TRAP_PORT, '127.0.0.1', ok)
  })
})
test.afterAll(() => { trapServer.close() })

test.beforeEach(async ({ context }) => {
  trapped.length = 0
  await context.setExtraHTTPHeaders({ Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` })
  await context.addInitScript(() => {
    localStorage.setItem('locale', 'en')
    localStorage.setItem('tour-seen', 'true')
  })
})

const emailPath = (att: number) => `/email/${process.env.LAYOUT_IMAGE_EMAIL}?tab=attachments&att=${att}`

async function open(page: Page, att: number) {
  await page.goto(process.env.LAYOUT_BASE_URL + emailPath(att))
  const viewer = page.getByTestId('image-preview')
  const img = viewer.locator('img')
  await expect(img).toBeVisible()
  return { viewer, img, stage: viewer.getByRole('group'), percent: viewer.getByTestId('image-zoom') }
}
const box = async (l: Locator) => (await l.boundingBox())!

for (const att of [SVG, UNLABELLED_SVG]) {
  test(`draws an SVG and loads nothing it points at (attachment ${att})`, async ({ page }) => {
    const { img } = await open(page, att)
    expect(await img.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth > 0)).toBe(true)
    await page.waitForTimeout(500)
    expect(trapped).toEqual([])

    await page.goto(process.env.LAYOUT_BASE_URL + (await img.getAttribute('src'))!)
    await page.waitForTimeout(500)
    expect(trapped, 'opened directly').toEqual([])
  })
}

test('zooms, moves and returns to fit', async ({ page }) => {
  const { img, stage } = await open(page, SVG)
  const fitted = await box(img)
  const s = await box(stage)

  // The point under the pointer stays put.
  const at = { x: s.x + s.width / 2 + 100, y: s.y + s.height / 2 + 50 }
  await page.mouse.move(at.x, at.y)
  await page.keyboard.down('Control')
  await page.mouse.wheel(0, -50)
  await page.mouse.wheel(0, -50)
  await page.keyboard.up('Control')
  await expect.poll(async () => (await box(img)).width).toBeGreaterThan(fitted.width * 1.5)
  const zoomed = await box(img)
  expect((at.x - zoomed.x) / zoomed.width).toBeCloseTo((at.x - fitted.x) / fitted.width, 2)

  await page.mouse.down()
  await page.mouse.move(at.x - 40, at.y, { steps: 4 })
  await page.mouse.up()
  expect((await box(img)).x).toBeCloseTo(zoomed.x - 40, 0)

  // Arrows move the image and don't leave for the next email.
  const url = page.url()
  await page.keyboard.press('ArrowLeft')
  expect((await box(img)).x).toBeCloseTo(zoomed.x + 20, 0)
  expect(page.url()).toBe(url)

  // It can't be dragged out of sight.
  await page.mouse.down()
  await page.mouse.move(at.x + 5000, at.y, { steps: 4 })
  await page.mouse.up()
  expect((await box(img)).x).toBeCloseTo(s.x, 0)

  await page.keyboard.press('0')
  expect((await box(img)).width).toBeCloseTo(fitted.width, 0)
})

test('zooms to 8 times: a PNG from its own size, an SVG from the fitted size', async ({ page }) => {
  for (const att of [PNG, SVG]) {
    const { img, viewer } = await open(page, att)
    const fitted = await box(img)
    const zoomIn = viewer.getByRole('button', { name: 'Zoom in' })
    while (await zoomIn.isEnabled()) await zoomIn.click()
    expect((await box(img)).width / fitted.width).toBeCloseTo(8, 1)
  }
})

test('pinching with two fingers zooms', async ({ page }) => {
  const { img, stage } = await open(page, SVG)
  const fitted = await box(img)
  const s = await box(stage)
  const [cx, cy] = [s.x + s.width / 2, s.y + 200]
  const cdp = await page.context().newCDPSession(page)
  const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', half?: number) =>
    cdp.send('Input.dispatchTouchEvent', {
      type,
      touchPoints: half === undefined ? [] : [{ x: cx - half, y: cy, id: 0 }, { x: cx + half, y: cy, id: 1 }],
    })
  await touch('touchStart', 50)
  for (const half of [60, 80, 100]) await touch('touchMove', half)
  await touch('touchEnd')
  expect((await box(img)).width / fitted.width).toBeCloseTo(2, 1)
})

test('a plain wheel does not zoom inside an email', async ({ page }) => {
  const { stage, percent } = await open(page, SVG)
  const before = await percent.textContent()
  await stage.hover()
  await page.mouse.wheel(0, -100)
  await page.waitForTimeout(200)
  await expect(percent).toHaveText(before!)
})

test('turns in quarter steps and fits again', async ({ page }) => {
  const { img, stage, viewer } = await open(page, SVG)
  await viewer.getByRole('button', { name: 'Rotate right' }).click()
  const turned = await box(img)
  const s = await box(stage)
  expect(turned.height).toBeGreaterThan(turned.width)
  expect(turned.height).toBeLessThanOrEqual(s.height + 1)
  await viewer.getByRole('button', { name: 'Rotate left' }).click()
  const back = await box(img)
  expect(back.width).toBeGreaterThan(back.height)
})

test('keeps a small image at its own size and remembers the background', async ({ page }) => {
  const { stage, percent, viewer } = await open(page, PNG)
  await expect(percent).toHaveText('100%')
  await expect(stage).toHaveAttribute('data-background', 'checker')
  await viewer.getByTestId('image-background').click()
  await viewer.getByTestId('image-background').click()
  await expect(stage).toHaveAttribute('data-background', 'dark')
  const again = await open(page, SVG)
  await expect(again.stage).toHaveAttribute('data-background', 'dark')
})

test('offers a download for an image the browser cannot draw', async ({ page }) => {
  await page.goto(process.env.LAYOUT_BASE_URL + emailPath(HEIC))
  const alert = page.getByRole('alert')
  await expect(alert).toContainText("can't be shown")
  await expect(alert.getByRole('link', { name: 'Download' })).toBeVisible()
})

test('in the attachments dialog the wheel and shortcuts work straight away', async ({ page }) => {
  await page.goto(`${process.env.LAYOUT_BASE_URL}/attachments`)
  await page.getByText('logo.svg').first().click()
  const viewer = page.getByRole('dialog').getByTestId('image-preview')
  const percent = viewer.getByTestId('image-zoom')
  await expect(viewer.locator('img')).toBeVisible()
  const fit = await percent.textContent()
  await page.keyboard.press('+')
  await expect(percent).not.toHaveText(fit!)
  await page.keyboard.press('0')
  await expect(percent).toHaveText(fit!)
  await viewer.getByRole('group').hover()
  await page.mouse.wheel(0, -100)
  await expect(percent).not.toHaveText(fit!)
})
