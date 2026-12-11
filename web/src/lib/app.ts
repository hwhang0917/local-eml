export const APP_NAME = 'Local Eml'
export const REPO_URL = 'https://github.com/hwhang0917/local-eml'
export const DOCS_URL = 'https://local-eml.runfridge.dev/docs/'

// The docs site keeps translated pages under /<locale>/; English is the root.
const DOCS_LOCALES: Record<string, string> = { ko: 'ko', ja: 'ja', 'zh-CN': 'zh' }

export function docsUrl(locale: string): string {
  return locale in DOCS_LOCALES ? `${DOCS_URL}${DOCS_LOCALES[locale]}/` : DOCS_URL
}

/** The docs section on moving the web version's library to the desktop app. */
export function webToDesktopUrl(locale: string): string {
  return docsUrl(locale) + 'web-version#web-to-desktop'
}

export function pageTitle(part?: string): string {
  return part ? `${APP_NAME} | ${part}` : APP_NAME
}
