import { createI18n } from 'vue-i18n'
// English is the fallback, so it ships in the main chunk. Korean, Japanese and
// Chinese (~90 kB each) load on demand, so the first paint only pulls the one
// in use.
import en from './locales/en.json'

// 'zh-CN' is Simplified Chinese. It carries its region so Traditional Chinese
// can be added beside it later as 'zh-TW'.
export const LOCALES = ['en', 'ko', 'ja', 'zh-CN'] as const
export type Locale = (typeof LOCALES)[number]

function isLocale(v: string | null | undefined): v is Locale {
  return (LOCALES as readonly string[]).includes(v ?? '')
}

const STORAGE_KEY = 'locale'

function detectInitial(): Locale {
  const stored = localStorage.getItem(STORAGE_KEY)
  if (isLocale(stored)) return stored
  return fromBrowser(navigator.language) ?? 'en'
}

/**
 * The UI language for a browser language tag such as "ko-KR" or "zh-Hans-CN".
 * Every Chinese variant gets Simplified Chinese for now, the only Chinese
 * there is; route zh-TW, zh-HK and zh-Hant here when Traditional arrives.
 */
export function fromBrowser(tag: string | undefined): Locale | null {
  const lang = tag?.toLowerCase().split('-')[0]
  if (lang === 'zh') return 'zh-CN'
  return isLocale(lang) ? lang : null
}

const initial = detectInitial()

export const i18n = createI18n({
  legacy: false,
  locale: initial,
  fallbackLocale: 'en',
  // Typed as every locale so it accepts 'ko', 'ja' and 'zh-CN'; their messages arrive via ensureMessages.
  messages: { en } as Record<Locale, typeof en>,
})

const loaders: Record<Exclude<Locale, 'en'>, () => Promise<{ default: typeof en }>> = {
  ko: () => import('./locales/ko.json'),
  ja: () => import('./locales/ja.json'),
  'zh-CN': () => import('./locales/zh-CN.json'),
}

// Japanese and Chinese each get their own Noto Sans (see style.css). The
// font-face rules (about 100 unicode-range slices per font) load with the
// language, so the other languages never carry them, and the browser then
// fetches only the slices whose characters are on screen.
const fontLoaders: Partial<Record<Locale, () => Promise<unknown>>> = {
  ja: () => import('@fontsource-variable/noto-sans-jp/wght.css'),
  'zh-CN': () => import('@fontsource-variable/noto-sans-sc/wght.css'),
}

async function ensureMessages(loc: Locale) {
  if (loc === 'en' || i18n.global.availableLocales.includes(loc)) return
  // A font that fails to load only costs the typeface, never the language.
  const font = fontLoaders[loc]?.().catch((err) => console.error('font load failed', err))
  const mod = await loaders[loc]()
  await font
  i18n.global.setLocaleMessage(loc, mod.default)
}

/** Resolves once the starting locale's messages are in place. main.ts awaits it before mounting. */
export const i18nReady: Promise<void> = ensureMessages(initial).catch((err) => {
  // A missing chunk (stale tab after an upgrade) must not leave a blank page:
  // fall back to English instead.
  console.error('locale load failed', err)
  i18n.global.locale.value = 'en'
  document.documentElement.lang = 'en'
})

document.documentElement.lang = initial

export async function setLocale(loc: Locale) {
  await ensureMessages(loc)
  i18n.global.locale.value = loc
  localStorage.setItem(STORAGE_KEY, loc)
  document.documentElement.lang = loc
}
