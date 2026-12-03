import { api } from '@/lib/api'
import { shortSHA } from '@/lib/format'

// Mirrors maxSubjectRunes in internal/exporter/selection.go.
const MAX_SUBJECT_CHARS = 60

/**
 * The name a downloaded message is saved under: its subject made safe for
 * every OS, or "email-<sha8>" when it has none. Mirrors EmailFileName in
 * internal/exporter/selection.go, which names the plain-download fallback.
 */
export function emlFileName(subject: string, sha: string): string {
  let out = ''
  let n = 0
  let space = false
  for (let ch of subject) {
    if (n >= MAX_SUBJECT_CHARS) break
    if ('<>:"/\\|?*'.includes(ch) || /\p{Cc}/u.test(ch)) {
      ch = '_'
    } else if (/\s/u.test(ch)) {
      if (space) continue
      ch = ' '
    }
    space = ch === ' '
    out += ch
    n++
  }
  out = out.trim().replace(/[. ]+$/, '')
  return (out || `email-${shortSHA(sha)}`) + '.eml'
}

// showSaveFilePicker is Chromium-only (Chrome, Edge, Opera) and not yet in
// TypeScript's DOM lib.
type SavePicker = (opts: {
  suggestedName?: string
  types?: { description?: string; accept: Record<string, string[]> }[]
}) => Promise<FileSystemFileHandle & { createWritable(): Promise<WritableStream & { abort(): Promise<void> }> }>

export type SaveResult = 'saved' | 'cancelled' | 'downloaded'

/**
 * Saves a message's original .eml. Where the browser has a Save As dialog
 * (showSaveFilePicker), the user picks the folder and name; elsewhere it is a
 * normal download, which lands wherever the browser saves downloads (or asks,
 * if the user turned that on).
 *
 * The picker opens before anything is fetched: it needs the click's user
 * activation, which an await on the network could outlast.
 */
export async function saveEml(sha: string, subject: string, typeLabel: string): Promise<SaveResult> {
  const name = emlFileName(subject, sha)
  const picker = (window as unknown as { showSaveFilePicker?: SavePicker }).showSaveFilePicker
  if (typeof picker === 'function') {
    let handle: Awaited<ReturnType<SavePicker>> | null = null
    try {
      handle = await picker({
        suggestedName: name,
        types: [{ description: typeLabel, accept: { 'message/rfc822': ['.eml'] } }],
      })
    } catch (err) {
      if ((err as DOMException)?.name === 'AbortError') return 'cancelled'
      // SecurityError (e.g. inside a cross-origin frame) and friends: fall
      // back to a plain download rather than failing the click.
    }
    if (handle) {
      const res = await api.fetchRaw(sha)
      const writable = await handle.createWritable()
      try {
        if (res.body) {
          await res.body.pipeTo(writable) // closes the file when done
        } else {
          const w = writable.getWriter()
          await w.write(await res.arrayBuffer())
          await w.close()
        }
      } catch (err) {
        await writable.abort().catch(() => {})
        throw err
      }
      return 'saved'
    }
  }
  const a = document.createElement('a')
  a.href = api.rawDownloadURL(sha)
  a.download = name
  document.body.append(a)
  a.click()
  a.remove()
  return 'downloaded'
}
