import DefaultTheme from 'vitepress/theme'
import type { Theme } from 'vitepress'
import { movedTo } from './moved'
import './custom.css'

function followMoved(go: (to: string) => void) {
  const base = '/docs/'
  const { pathname, hash } = window.location
  if (!pathname.startsWith(base)) return
  const path = pathname.slice(base.length).replace(/\.html$/, '')
  const to = movedTo(path, hash)
  if (to) return go(base + to)
  // Korean and Japanese heading ids used to be decomposed (NFKD), so links
  // copied from the address bar before December 2026 carry that form.
  const id = decodeURIComponent(hash.slice(1))
  if (id && id !== id.normalize('NFC')) go(pathname + '#' + encodeURIComponent(id.normalize('NFC')))
}

export default {
  extends: DefaultTheme,
  enhanceApp({ router }) {
    if (typeof window === 'undefined') return
    // On the first load the app isn't mounted yet, so reload at the new
    // address; after that, move within the app.
    followMoved((to) => window.location.replace(to))
    const prev = router.onAfterRouteChange
    router.onAfterRouteChange = (to) => {
      prev?.(to)
      followMoved((url) => router.go(url))
    }
  },
} satisfies Theme
