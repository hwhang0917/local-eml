import { test, expect, type Page } from '@playwright/test'
import { findBadBreaks, type Problem } from './check'

const LOCALES = ['en', 'ko', 'ja', 'zh-CN'] as const

// From the smallest supported window (360px, the app window's minimum) up to
// a laptop. Mid-word breaks only show at some widths, so this steps through
// the range rather than testing a few phone/desktop presets.
const WIDTHS = [360, 400, 440, 480, 520, 560, 600, 640, 680, 720, 768, 820, 900, 1024, 1280]
const HEIGHT = 800

// Settings > General > Text size. The default (md) runs every width; the
// largest (xl) needs the most room, so it runs too, on fewer widths.
const TEXT_SIZES: { size: string; widths: number[] }[] = [
  { size: 'md', widths: WIDTHS },
  { size: 'xl', widths: [360, 480, 640, 768, 900, 1024, 1280] },
]

type Target = {
  name: string
  path: string | (() => string)
  // Brings the page into the state to check (open a tab, a menu, ...).
  prepare?: (page: Page) => Promise<void>
  // Extra localStorage settings for this target.
  storage?: Record<string, string>
  // Only these widths (e.g. a menu that only exists in narrow windows).
  widths?: number[]
}

const TARGETS: Target[] = [
  { name: 'library', path: '/' },
  {
    // Below sm the header pages fold into a menu.
    name: 'nav menu',
    path: '/',
    widths: [360, 480, 600],
    prepare: async (page) => {
      await page.locator('[data-tour="nav-menu"]').click()
      await page.getByRole('menu').waitFor()
    },
  },
  {
    // Three columns need lg; narrower windows fall back to the list.
    name: 'library folder view',
    path: '/',
    storage: { 'settings-mail-layout': 'folders' },
    widths: [1024, 1280],
    prepare: async (page) => {
      await page.getByTestId('folder-view').waitFor()
    },
  },
  { name: 'viewer', path: () => `/email/${process.env.LAYOUT_EMAIL}` },
  {
    name: 'viewer attachments tab',
    path: () => `/email/${process.env.LAYOUT_EMAIL}`,
    prepare: async (page) => {
      await page.getByRole('tab').last().click()
    },
  },
  { name: 'attachments', path: '/attachments' },
  { name: 'contacts', path: '/contacts' },
  { name: 'contact', path: '/contacts/person?address=minjun.kim%40example.co.kr' },
  { name: 'import', path: '/import' },
  { name: 'export', path: '/export' },
  { name: 'stats', path: '/stats' },
  ...[
    'general',
    'reading',
    'search',
    'categories',
    'my-addresses',
    'maintenance',
    'duplicates',
    'flagged',
    'backup',
    'privacy',
    'agents',
    'about',
  ].map((s) => ({ name: `settings ${s}`, path: `/settings/${s}` })),
]

test.describe.configure({ mode: 'parallel' })

async function settle(page: Page) {
  await page.evaluate(() => document.fonts.ready)
  // Two frames: the resize lays out, then width-based components re-render.
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
  await page.waitForTimeout(50)
}

for (const { size, widths: sizeWidths } of TEXT_SIZES) {
  for (const locale of LOCALES) {
    for (const target of TARGETS) {
      const widths = target.widths ? target.widths.filter((w) => w <= sizeWidths[sizeWidths.length - 1]) : sizeWidths
      test(`${target.name} (${locale}, text ${size})`, async ({ browser }) => {
        const widest = Math.max(...widths)
        const context = await browser.newContext({
          baseURL: process.env.LAYOUT_BASE_URL,
          extraHTTPHeaders: { Authorization: `Bearer ${process.env.LAYOUT_TOKEN}` },
          viewport: { width: widest, height: HEIGHT },
          locale,
        })
        await context.addInitScript(
          (items) => {
            for (const [k, v] of Object.entries(items)) localStorage.setItem(k, v)
          },
          { locale, 'tour-seen': 'true', 'settings-text-size': size, ...target.storage },
        )
        const page = await context.newPage()
        const path = typeof target.path === 'function' ? target.path() : target.path
        await page.goto(path)
        await page.waitForLoadState('networkidle')
        if (target.prepare) await target.prepare(page)

        const found = new Map<string, { p: Problem; widths: number[] }>()
        // Widest first: the page loaded at that size, then shrinks like a
        // user narrowing the window.
        for (const width of [...widths].sort((a, b) => b - a)) {
          await page.setViewportSize({ width, height: HEIGHT })
          await settle(page)
          for (const p of await page.evaluate(findBadBreaks)) {
            const key = `${p.kind}|${p.where}|${p.text}`
            const hit = found.get(key) ?? { p, widths: [] }
            hit.widths.push(width)
            found.set(key, hit)
          }
        }
        await context.close()

        const report = [...found.values()]
          .map(({ p, widths }) => `  [${p.kind}] "${p.text}" at ${widths.sort((a, b) => a - b).join(', ')}px — ${p.where}`)
          .join('\n')
        expect(report, `bad line breaks on ${target.name} (${locale}, text ${size}):\n${report}`).toBe('')
      })
    }
  }
}
