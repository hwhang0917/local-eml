// Zip attachments preview as a file list read from the archive's table of
// contents on the server; nothing is extracted. Mirrors ziplist.IsZip: the
// extension wins, and Office/HWPX files (zips inside) are not listed.
const ZIP_TYPES = ['application/zip', 'application/x-zip-compressed', 'application/x-zip']

export function isZip(filename: string | undefined, contentType: string | undefined): boolean {
  const name = (filename ?? '').toLowerCase()
  const dot = name.lastIndexOf('.')
  if (dot >= 0) return name.slice(dot + 1) === 'zip'
  const ct = (contentType ?? '').toLowerCase().split(';')[0].trim()
  return ZIP_TYPES.includes(ct)
}

/** Splits "a/b/c.txt" into its folder ("a/b/") and base name ("c.txt"). */
export function splitPath(path: string): { dir: string; base: string } {
  const i = path.lastIndexOf('/')
  return i < 0 ? { dir: '', base: path } : { dir: path.slice(0, i + 1), base: path.slice(i + 1) }
}
