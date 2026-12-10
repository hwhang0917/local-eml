import { createI18n } from 'vue-i18n'
// English is the fallback, so it ships in the main chunk. Korean and Japanese
// (~90 kB each) load on demand, so the first paint only pulls the one in use.
import en from './locales/en.json'

export const LOCALES = ['en', 'ko', 'ja'] as const
export type Locale = (typeof LOCALES)[number]

function isLocale(v: string | null | undefined): v is Locale {
  return (LOCALES as readonly string[]).includes(v ?? '')
}

const STORAGE_KEY = 'locale'

function detectInitial(): Locale {
  const stored = localStorage.getItem(STORAGE_KEY)
  if (isLocale(stored)) return stored
  const browser = navigator.language?.toLowerCase().split('-')[0]
  return isLocale(browser) ? browser : 'en'
}

const initial = detectInitial()

export const i18n = createI18n({
  legacy: false,
  locale: initial,
  fallbackLocale: 'en',
  // Typed as all three so locale accepts 'ko' | 'ja'; their messages arrive via ensureMessages.
  messages: { en } as Record<Locale, typeof en>,
})

const loaders: Record<Exclude<Locale, 'en'>, () => Promise<{ default: typeof en }>> = {
  ko: () => import('./locales/ko.json'),
  ja: () => import('./locales/ja.json'),
}

async function ensureMessages(loc: Locale) {
  if (loc === 'en' || i18n.global.availableLocales.includes(loc)) return
  const mod = await loaders[loc]()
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
