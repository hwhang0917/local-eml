import { docPreviewKind, type DocPreviewKind } from '@/lib/docPreview'
import { isZip } from '@/lib/zipPreview'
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

export function previewKind(a: PreviewableAttachment): PreviewKind | null {
  const ct = (a.content_type ?? '').toLowerCase().split(';')[0].trim()
  const ext = (a.filename ?? '').toLowerCase().split('.').pop() ?? ''
  if (ct.startsWith('image/')) return ct.includes('svg') ? null : 'image'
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
