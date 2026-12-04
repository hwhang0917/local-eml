// Where the app lives. Normally "/", at the server's root. The in-browser demo
// (demo/unkernel) serves it under a sub-path such as /local-eml/demo/app/ and
// says so with <meta name="local-eml-base">, which its service worker adds.
// Browser navigations (the router, downloads, the message frame) must use the
// sub-path; plain fetches would work either way, but share it for simplicity.
const meta = typeof document === 'undefined' ? null : document.querySelector('meta[name="local-eml-base"]')
const raw = meta?.getAttribute('content') ?? '/'

export const APP_BASE = raw.endsWith('/') ? raw : raw + '/'
/** Prefix for server URLs such as /api/...: "" normally. */
export const API_ROOT = APP_BASE.slice(0, -1)
