import { ref } from 'vue'

// The desktop app shows this page in a window of its own (see
// cmd/local-eml/window_wails.go). There the page and the app talk over the
// web view's message channel:
//
//   page → app   plain strings, "local-eml:<verb> <argument>"
//   app → page   a "local-eml:host" CustomEvent on window
//
// In a browser there is no such channel and all of this stays inert.

type HostMessage =
  /** The app answers the page's hello. main: this is the app's first window. */
  | { type: 'hello'; main: boolean }
  /** The app wants a yes/no before it closes; see closePrompt. */
  | { type: 'confirm-close'; reason: 'temporary' | 'windows'; windows: number }

interface HostWindow {
  chrome?: { webview?: { postMessage?: (msg: string) => void } }
  webkit?: { messageHandlers?: { external?: { postMessage?: (msg: string) => void } } }
}

function post(msg: string): boolean {
  const w = window as unknown as HostWindow
  try {
    const webview2 = w.chrome?.webview
    if (webview2?.postMessage) {
      webview2.postMessage(msg)
      return true
    }
    const webkit = w.webkit?.messageHandlers?.external
    if (webkit?.postMessage) {
      webkit.postMessage(msg)
      return true
    }
  } catch {
    /* no host after all */
  }
  return false
}

/** True once the desktop app has answered: this page is in its window. */
export const inAppWindow = ref(false)

/** Set while the app waits for a yes/no before closing. */
export const closePrompt = ref<{ reason: 'temporary' | 'windows'; windows: number } | null>(null)

/** Tells the app the user said yes to closing. */
export function confirmClose() {
  closePrompt.value = null
  post('local-eml:close-confirmed')
}

/**
 * Opens url in another app window. A web view's own popup shows a bare
 * browser frame with an address bar, so new-tab requests go to the app,
 * which opens a proper window (or the default browser for another site).
 */
function openInApp(url: string): boolean {
  if (!inAppWindow.value) return false
  let abs: URL
  try {
    abs = new URL(url, window.location.href)
  } catch {
    return false
  }
  if (abs.protocol !== 'http:' && abs.protocol !== 'https:') return false
  return post('local-eml:open ' + abs.href)
}

function wantsNewWindow(e: MouseEvent, a: HTMLAnchorElement): boolean {
  if (a.hasAttribute('download')) return false
  return a.target === '_blank' || e.button === 1 || e.ctrlKey || e.metaKey || e.shiftKey
}

function onLinkClick(e: MouseEvent) {
  if (e.defaultPrevented || (e.button !== 0 && e.button !== 1)) return
  const a = (e.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null
  if (!a || !wantsNewWindow(e, a)) return
  if (openInApp(a.href)) e.preventDefault()
}

let started = false

/** Says hello to the desktop app, if there is one. Safe to call twice. */
export function startHost() {
  if (started) return
  started = true
  window.addEventListener('local-eml:host', (ev) => {
    const msg = (ev as CustomEvent<HostMessage>).detail
    if (msg?.type === 'hello') {
      inAppWindow.value = true
    } else if (msg?.type === 'confirm-close') {
      closePrompt.value = { reason: msg.reason, windows: msg.windows }
      // Without this the app assumes the page can't ask and shows its own
      // plain dialog.
      post('local-eml:ack')
    }
  })
  // The app only runs script in a page that has announced itself this way.
  if (!post('wails:runtime:ready')) return
  post('local-eml:hello')

  // The window's title bar doesn't follow the page title by itself.
  const sendTitle = () => post('local-eml:title ' + document.title)
  sendTitle()
  const titleEl = document.querySelector('title')
  if (titleEl) new MutationObserver(sendTitle).observe(titleEl, { childList: true, characterData: true, subtree: true })

  // Bubble phase, so a handler that deals with the click itself (the
  // open-link confirmation) wins.
  window.addEventListener('click', onLinkClick)
  window.addEventListener('auxclick', onLinkClick)
  const browserOpen = window.open.bind(window)
  window.open = (url?: string | URL, target?: string, features?: string) => {
    if (url && openInApp(String(url))) return null
    return browserOpen(url, target, features)
  }
}
