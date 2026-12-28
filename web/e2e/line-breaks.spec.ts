import { test, expect, type Page } from '@playwright/test'
import { findBadBreaks, type Problem } from './check'

const LOCALES = ['en', 'ko', 'ja', 'zh-CN'] as const

// From the smallest supported window (360px, the app window's minimum) up to
// a laptop. Mid-word breaks only show at some widths, so this steps through
// the range rather than testing a few phone/desktop presets.
const WIDTHS = [360, 400, 440, 480, 520, 560, 600, 640, 680, 720, 768, 820, 900, 1024, 1280]
const HEIGHT = 800

// Settings > Accessibility > Text size. The default (md) runs every width; the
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
  // Runs before the page loads (e.g. to fake API answers).
  setup?: (page: Page) => Promise<void>
  // The page keeps polling, so the network never goes idle; prepare waits.
  polls?: boolean
}

// Fakes a new release, and optionally an install in progress, so the
// new-version banner and the About page's progress bar render without GitHub.
function fakeUpdate(progress?: Record<string, unknown>) {
  return async (page: Page) => {
    const json = (body: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })
    await page.route('**/api/update/check*', (r) =>
      r.fulfill(json({
        current: '0.20.0',
        latest: 'v0.21.0',
        has_update: true,
        release_url: 'https://github.com/hwhang0917/local-eml/releases/tag/v0.21.0',
        can_install: true,
      })),
    )
    await page.route('**/api/update/notice', (r) => r.fulfill(json({ auto_check: true })))
    await page.route('**/api/update/progress', (r) =>
      r.fulfill(json(progress ?? { phase: 'idle', received: 0, size: 0 })),
    )
  }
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
  ...[0, 3].map((index) => ({
    name: index === 0 ? 'image viewer' : 'image viewer, unsupported image',
    path: () => `/email/${process.env.LAYOUT_IMAGE_EMAIL}?tab=attachments&att=${index}`,
    prepare: async (page: Page) => {
      await (index === 0 ? page.getByTestId('image-preview') : page.getByRole('alert')).waitFor()
    },
  })),
  ...[0, 2].map((index) => ({
    name: index === 0 ? 'read as text' : 'read as text, broken file',
    path: () => `/email/${process.env.LAYOUT_DOCUMENT_EMAIL}?tab=attachments&att=${index}`,
    storage: { 'attachment-read-as-text': 'true' },
    prepare: async (page: Page) => {
      await (index === 0 ? page.getByRole('heading', { level: 2, name: /1/ }).first() : page.getByRole('status').getByText(/\S/).first()).waitFor()
    },
  })),
  ...['zip file list', 'file inside a zip'].map((name, i) => ({
    name,
    path: () => `/email/${process.env.LAYOUT_DOCUMENT_EMAIL}?tab=attachments&att=3`,
    prepare: async (page: Page) => {
      await page.getByTestId('zip-preview').getByRole('button').first().waitFor()
      if (i === 1) await page.getByRole('button', { name: 'src/hello.py' }).click()
    },
  })),
  {
    name: 'delete dialog',
    path: () => `/email/${process.env.LAYOUT_EMAIL}`,
    prepare: async (page) => {
      await page.getByTestId('viewer-delete').click()
      await page.getByTestId('delete-block').waitFor()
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
    'accessibility',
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
  {
    name: 'update banner',
    path: '/',
    setup: fakeUpdate(),
    prepare: async (page) => {
      await page.getByTestId('update-banner').waitFor()
    },
  },
  {
    name: 'settings about update unreadable',
    path: '/settings/about',
    polls: true,
    setup: fakeUpdate({ phase: 'failed', code: 'unreadable_signature', to: 'v0.21.0', received: 0, size: 31_457_280, error: 'x' }),
    prepare: async (page: Page) => {
      await page.getByTestId('update-help').waitFor()
    },
  },
  ...['downloading', 'verifying', 'restarting', 'failed'].map((phase) => ({
    name: `settings about update ${phase}`,
    path: '/settings/about',
    polls: true,
    setup: fakeUpdate({
      phase,
      from: '0.20.0',
      to: 'v0.21.0',
      received: 12_582_912,
      size: 31_457_280,
      error: phase === 'failed' ? 'download: unexpected EOF' : undefined,
    }),
    prepare: async (page: Page) => {
      await page.getByTestId('update-progress').waitFor()
    },
  })),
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
        if (target.setup) await target.setup(page)
        const path = typeof target.path === 'function' ? target.path() : target.path
        await page.goto(path)
        await page.waitForLoadState(target.polls ? 'load' : 'networkidle')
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
