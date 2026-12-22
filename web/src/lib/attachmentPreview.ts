import { docPreviewKind, type DocPreviewKind } from '@/lib/docPreview'
import { isZip, splitPath } from '@/lib/zipPreview'
import { codePreview, type CodePreviewKind } from '@/lib/codePreview'

// Which in-app preview an attachment gets, if any. The email viewer's
// attachment tab and the attachment browser's preview modal both ask here, so
// a new kind added once shows up in both places.

// Larger plain-text attachments are a download, not a preview.
export const TEXT_PREVIEW_MAX_BYTES = 512 * 1024

export type PreviewKind = 'image' | 'pdf' | 'audio' | 'video' | 'text' | 'zip' | DocPreviewKind | CodePreviewKind

export interface PreviewableAttachment {
  filename?: string
  content_type?: string
  size: number
}

/** A file inside a zip, as the server lists it. */
export interface PreviewableEntry {
  name: string
  content_type?: string
  size: number
}

function typeAndExt(a: PreviewableAttachment): [ct: string, ext: string] {
  return [
    (a.content_type ?? '').toLowerCase().split(';')[0].trim(),
    (a.filename ?? '').toLowerCase().split('.').pop() ?? '',
  ]
}

/** An SVG by its type, or by its name when the sender gave no useful type (isSVG on the server). */
export function isSVG(a: PreviewableAttachment): boolean {
  const [ct, ext] = typeAndExt(a)
  return ct === 'image/svg+xml' || ct === 'image/svg' || (ct === 'application/octet-stream' && ext === 'svg')
}

/** The preview for a file inside a zip. A zip in a zip isn't opened further. */
export function zipEntryPreviewKind(f: PreviewableEntry): PreviewKind | null {
  const kind = previewKind(asAttachment(f))
  return kind === 'zip' ? null : kind
}

/** A zip's file described the way an attachment is, by its base name. */
export function asAttachment(f: PreviewableEntry): PreviewableAttachment & { filename: string } {
  return { filename: splitPath(f.name).base, content_type: f.content_type ?? 'application/octet-stream', size: f.size }
}

export function previewKind(a: PreviewableAttachment): PreviewKind | null {
  const [ct, ext] = typeAndExt(a)
  if (ct.startsWith('image/') || isSVG(a)) return 'image'
  // Browsers ignore Content-Disposition on subresources, so extension-guessed
  // images render even when the sender said application/octet-stream.
  if (ct === 'application/octet-stream' && ['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp'].includes(ext)) return 'image'
  if (ct === 'application/pdf') return 'pdf'
  const doc = docPreviewKind(a.filename, ct, a.size)
  if (doc) return doc
  if (isZip(a.filename, ct)) return 'zip'
  if (ct.startsWith('audio/')) return 'audio'
  if (ct.startsWith('video/')) return 'video'
  const code = codePreview(a.filename, ct, a.size)
  if (code) return code.kind
  if (ct === 'text/plain' && a.size <= TEXT_PREVIEW_MAX_BYTES) return 'text'
  return null
}
