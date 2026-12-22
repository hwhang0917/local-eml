import type { ZipEntry, ZipFile } from '@/lib/api'

// Zip attachments preview as a file list read from the archive's table of
// contents on the server; a file is unpacked only when opened. Mirrors ziplist.IsZip: the
// extension wins, and Office/HWPX files (zips inside) are not listed.
const ZIP_TYPES = ['application/zip', 'application/x-zip-compressed', 'application/x-zip']

export function isZip(filename: string | undefined, contentType: string | undefined): boolean {
  const name = (filename ?? '').toLowerCase()
  const dot = name.lastIndexOf('.')
  if (dot >= 0) return name.slice(dot + 1) === 'zip'
  const ct = (contentType ?? '').toLowerCase().split(';')[0].trim()
  return ZIP_TYPES.includes(ct)
}

/** The largest file the server unpacks from a zip (ziplist.MaxFileSize). */
export const ZIP_ENTRY_MAX_BYTES = 50 * 1024 * 1024

/**
 * Whether a file inside a zip can be opened or downloaded by itself. Search
 * results know less than a listing, so the server can still refuse those.
 */
export function canOpenEntry(f: ZipFile & Partial<Pick<ZipEntry, 'openable'>>): boolean {
  return f.openable ?? (!f.encrypted && f.size <= ZIP_ENTRY_MAX_BYTES)
}

/** Splits "a/b/c.txt" into its folder ("a/b/") and base name ("c.txt"). */
export function splitPath(path: string): { dir: string; base: string } {
  const i = path.lastIndexOf('/')
  return i < 0 ? { dir: '', base: path } : { dir: path.slice(0, i + 1), base: path.slice(i + 1) }
}
