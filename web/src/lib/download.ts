import { API_ROOT } from '@/lib/base'

// Downloads in the web version (demo/unkernel).
//
// There every request to the app goes through a service worker that relays it
// to the VM. A normal download (a link, a form post or a navigation that the
// server answers with Content-Disposition: attachment) asks the browser to
// stream that relayed response to disk, and some browsers drop it silently:
// nothing is saved and nothing is shown. So the web version fetches the file
// itself and saves it from a blob: URL, which every browser downloads. The
// files there are small (the whole library lives in the tab), so holding one
// in memory is fine. The desktop app keeps plain downloads, which stream to
// disk however large the file is.

/** True in the web version, where the app is served under a sub-path. */
export const FETCH_DOWNLOADS = API_ROOT !== ''

/** The file name from a Content-Disposition header, if it has one. */
export function dispositionFileName(header: string | null): string | null {
  if (!header) return null
  const star = /filename\*\s*=\s*([^']*)'[^']*'([^;]+)/i.exec(header)
  if (star) {
    try {
      return decodeURIComponent(star[2].trim().replace(/^"|"$/g, ''))
    } catch {
      // fall through to the plain parameter
    }
  }
  const plain = /filename\s*=\s*("((?:[^"\\]|\\.)*)"|[^;]+)/i.exec(header)
  if (!plain) return null
  return plain[2] !== undefined ? plain[2].replace(/\\(.)/g, '$1') : plain[1].trim()
}

/** Saves a blob under a name, the way a download link would. */
export function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.style.display = 'none'
  document.body.append(a)
  a.click()
  a.remove()
  // The download has its own copy once it starts; give slow browsers a minute.
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}

/**
 * Fetches url and saves the response as a file named after its
 * Content-Disposition (or fallbackName). Rejects on an error status, so the
 * caller can say what went wrong instead of nothing happening.
 */
export async function fetchDownload(url: string, init?: RequestInit, fallbackName = 'download'): Promise<string> {
  const res = await fetch(url, init)
  if (!res.ok) {
    const text = await res.text().catch(() => '')
    throw new Error(`${res.status} ${res.statusText}${text ? ': ' + text.trim() : ''}`)
  }
  const name = dispositionFileName(res.headers.get('content-disposition')) || fallbackName
  saveBlob(await res.blob(), name)
  return name
}

/**
 * Downloads url: a plain link in the desktop app, fetchDownload in the web
 * version. name is what a plain link suggests; the server's name wins on the
 * web, as it does for a plain link without one.
 */
export function startDownload(url: string, name?: string): Promise<unknown> {
  if (FETCH_DOWNLOADS) return fetchDownload(url, undefined, name || 'download')
  const a = document.createElement('a')
  a.href = url
  if (name !== undefined) a.download = name
  document.body.append(a)
  a.click()
  a.remove()
  return Promise.resolve()
}

const DOWNLOAD_PATH = /\/api\/(emails\/[^/]+\/(attachments\/\d+(\/entries\/\d+)?|raw)|exports\/)/

/**
 * In the web version, turns clicks on links that download from the server
 * (attachments, original messages, exports) into fetchDownload, so links in
 * templates need no change. onError reports a failed download.
 */
export function installDownloadLinks(onError: (err: unknown) => void) {
  if (!FETCH_DOWNLOADS) return
  document.addEventListener(
    'click',
    (ev) => {
      if (ev.defaultPrevented || ev.button !== 0) return
      const a = (ev.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null
      if (!a || a.href.startsWith('blob:')) return
      const url = new URL(a.href, location.href)
      if (url.origin !== location.origin || !url.pathname.startsWith(API_ROOT + '/api/')) return
      if (url.searchParams.has('inline') || !DOWNLOAD_PATH.test(url.pathname)) return
      ev.preventDefault()
      fetchDownload(url.href, undefined, a.getAttribute('download') || 'download').catch(onError)
    },
    true,
  )
}
