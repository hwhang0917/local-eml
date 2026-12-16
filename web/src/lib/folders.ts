import type { EmailFolder, FolderCount, MailSource, MailSourceKind } from '@/lib/api'

/**
 * The folder view's sidebar, built from GET /api/folders. Accounts (IMAP
 * logins, S3 buckets) get a foldable section each; imported files (PST, mbox,
 * zip, a picked folder, loose uploads) share one "Imported files" section, a
 * row per file with its own folders under it.
 */

/** Sources you keep syncing, shown as their own sections. */
export const ACCOUNT_KINDS: readonly MailSourceKind[] = ['imap', 's3']

export function isAccount(s: { kind: MailSourceKind }) {
  return ACCOUNT_KINDS.includes(s.kind)
}

/**
 * What the list shows: everything, a role across accounts, Unsorted, or one
 * folder (by id, with its subfolders). It is also the ?f= of the address.
 */
export type FolderSel = 'all' | 'inbox' | 'sent' | 'none' | `${number}`

export function parseFolderSel(v: string): FolderSel {
  if (v === 'inbox' || v === 'sent' || v === 'none') return v
  if (/^\d+$/.test(v)) return v as `${number}`
  return 'all'
}

/** The search clause that limits the list to sel; "" for all mail. */
export function folderClause(sel: FolderSel): string {
  return sel === 'all' ? '' : `folder:${sel}`
}

export interface FolderNode {
  id: number
  path: string
  /** The folder's shown name: its label, else the last part of its path. */
  name: string
  /** The name the source gave it, the last part of its path. */
  original: string
  /** Levels below the source's top (0 for "Inbox", 1 for "Inbox/Projects"). */
  depth: number
  role?: 'inbox' | 'sent'
  /** This folder and everything under it. */
  total: number
  unread: number
  /** This folder's own mail: what the list shows when it is picked. */
  own: { total: number, unread: number }
  hasChildren: boolean
}

/**
 * Turns a source's flat folder list into rows in tree order with rolled-up
 * counts. The source's own folder (path "") is returned separately: it is
 * the section header or the file row, not a row of its own.
 */
export function folderNodes(src: MailSource): { root: FolderNode, children: FolderNode[] } {
  const byPath = new Map<string, FolderCount>(src.folders.map((f) => [f.path, f]))
  const sorted = [...src.folders].sort((a, b) => cmpPath(a.path, b.path))
  const nodes = sorted.map((f): FolderNode => {
    const prefix = f.path === '' ? '' : f.path + '/'
    let total = 0
    let unread = 0
    for (const g of src.folders) {
      if (g.path === f.path || f.path === '' || g.path.startsWith(prefix)) {
        total += g.total
        unread += g.unread
      }
    }
    const segs = f.path === '' ? [] : f.path.split('/')
    return {
      id: f.id,
      path: f.path,
      name: f.label || (segs.at(-1) ?? ''),
      original: segs.at(-1) ?? '',
      depth: Math.max(segs.length - 1, 0),
      role: f.role,
      total,
      unread,
      own: { total: f.total, unread: f.unread },
      hasChildren: src.folders.some((g) => g.path !== f.path && (f.path === '' ? g.path !== '' : g.path.startsWith(prefix))),
    }
  })
  const root = nodes.find((n) => n.path === '') ?? {
    id: byPath.get('')?.id ?? 0, path: '', name: '', original: '', depth: 0, total: 0, unread: 0,
    own: { total: 0, unread: 0 }, hasChildren: nodes.length > 0,
  }
  return { root, children: nodes.filter((n) => n.path !== '') }
}

// Folders sort by path, segment by segment, with "Inbox" and "Sent" first
// among their siblings the way mail programs list them.
function cmpPath(a: string, b: string): number {
  const as = a.split('/')
  const bs = b.split('/')
  for (let i = 0; i < Math.min(as.length, bs.length); i++) {
    if (as[i] === bs[i]) continue
    const ra = rank(as[i]!)
    const rb = rank(bs[i]!)
    if (ra !== rb) return ra - rb
    return as[i]!.localeCompare(bs[i]!)
  }
  return as.length - bs.length
}

function rank(seg: string) {
  const s = seg.toLowerCase()
  if (s === 'inbox' || s === '받은편지함' || s === '받은 편지함') return 0
  if (s.startsWith('sent') || s.startsWith('보낸')) return 1
  return 2
}

/** Hides children of folded folders. folded holds folder ids. */
export function visibleNodes(nodes: FolderNode[], folded: Set<number>): FolderNode[] {
  const out: FolderNode[] = []
  let hideBelow: string | null = null
  for (const n of nodes) {
    if (hideBelow !== null && n.path.startsWith(hideBelow)) continue
    hideBelow = null
    out.push(n)
    if (n.hasChildren && folded.has(n.id)) hideBelow = n.path + '/'
  }
  return out
}

/** "a@example.com › Sent", "2019-backup.pst › Inbox", or just the source. */
export function folderLabel(f: EmailFolder, uploadsName: string): string {
  const src = f.source_kind === 'upload' ? uploadsName : f.source_name
  return f.path ? `${src} › ${f.path.replaceAll('/', ' › ')}` : src
}

/**
 * A folder's path with every renamed folder on it shown by its new name,
 * joined with " › ": "Takeout › 메일 › Starred".
 */
export function displayPath(src: MailSource, path: string): string {
  if (!path) return ''
  const labels = new Map(src.folders.filter((f) => f.label).map((f) => [f.path, f.label!]))
  const segs = path.split('/')
  return segs.map((seg, i) => labels.get(segs.slice(0, i + 1).join('/')) ?? seg).join(' › ')
}
