import { ref } from 'vue'

// The desktop app shows this page in a window of its own (see
// cmd/local-eml/window_wails.go). There the page and the app talk over the
// web view's message channel:
//
//   page → app   plain strings, "local-eml:<verb> <argument>"
//   app → page   a "local-eml:host" CustomEvent on window
//
// In a browser there is no such channel and all of this stays inert.
//
// New-tab links and the window title are handled by a script the app puts in
// every page itself (cmd/local-eml/window_host.js), so they also work when
// the window shows an older server's pages. This file only adds what needs
// the page: asking the close question in the app's own dialog and language.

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
  // The app runs script only in a page that has announced itself this way.
  // (The app announces every page itself as well.)
  if (!post('wails:runtime:ready')) return
  post('local-eml:hello')
}
