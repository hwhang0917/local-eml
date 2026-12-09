import { toast } from 'vue-sonner'
import { i18n } from '@/i18n'
import { api, type BulkResult, type PriorCategory } from '@/lib/api'
import { isTypingTarget } from '@/lib/keys'

// Undo and redo for the reversible mail actions: star, read/unread and
// category, one message or a bulk selection. Ctrl+Z (⌘Z) steps back,
// Ctrl+Shift+Z (⌘⇧Z) or Ctrl+Y steps forward again.
//
// The history lives in memory for this tab only and is gone on reload: an
// entry holds the exact messages an action changed, and after a reload,
// another tab or a sync those may no longer say what the person remembers
// doing. Delete is not here: it removes the .eml file from disk, so there is
// nothing left to put back.

/**
 * How many steps back Ctrl+Z can go. Every entry is one click or one bulk
 * action, so 50 covers a long cleanup session. Normal use keeps a few KB; the
 * worst case (50 bulk actions of 2,000 messages) is about 13 MB of shas.
 */
export const UNDO_LIMIT = 50

export interface UndoEntry {
  /** What was done, as the action's toast said it: "Marked 12 as read". */
  label: string
  undo: () => Promise<void>
  redo: () => Promise<void>
}

const past: UndoEntry[] = []
const future: UndoEntry[] = []
let busy = false
const listeners = new Set<() => void>()

const t = (key: string, named: Record<string, unknown> = {}) => i18n.global.t(key, named)

/** Calls fn after every undo or redo, so lists can refetch what moved. */
export function onUndoApplied(fn: () => void): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

function emit() {
  for (const l of listeners) {
    try {
      l()
    } catch {
      /* one list failing to refresh must not stop the others */
    }
  }
}

/** Puts a finished action on the history. A new action ends any redo trail. */
export function recordUndo(e: UndoEntry) {
  past.push(e)
  if (past.length > UNDO_LIMIT) past.shift()
  future.length = 0
}

/** For tests: forget everything. */
export function clearUndo() {
  past.length = 0
  future.length = 0
}

async function step(kind: 'undo' | 'redo') {
  if (busy) return
  const from = kind === 'undo' ? past : future
  const to = kind === 'undo' ? future : past
  const e = from.pop()
  if (!e) {
    toast(t(kind === 'undo' ? 'undo.nothing_to_undo' : 'undo.nothing_to_redo'))
    return
  }
  busy = true
  try {
    await e[kind]()
    to.push(e)
    toast.success(t(kind === 'undo' ? 'undo.undone' : 'undo.redone', { action: e.label }), {
      action: {
        label: t(kind === 'undo' ? 'undo.redo' : 'undo.undo'),
        onClick: () => { if (to[to.length - 1] === e) void step(kind === 'undo' ? 'redo' : 'undo') },
      },
    })
  } catch (err) {
    // The entry is dropped: retrying a step the server refused (a category
    // deleted since, say) would only fail the same way.
    toast.error(t(kind === 'undo' ? 'undo.undo_failed' : 'undo.redo_failed'), { description: String(err) })
  } finally {
    busy = false
    emit()
  }
}

export const undo = () => step('undo')
export const redo = () => step('redo')

/**
 * The Undo button for an action's own toast. It only acts while that action
 * is still the latest one; older toasts would otherwise undo something else.
 */
export function undoAction(e: UndoEntry) {
  return {
    label: t('undo.undo'),
    onClick: () => { if (past[past.length - 1] === e) void undo() },
  }
}

/**
 * Ctrl/⌘+Z undoes, Ctrl/⌘+Shift+Z and Ctrl+Y redo. Left alone while typing,
 * so text fields keep their own undo.
 */
export function onUndoKeydown(e: KeyboardEvent) {
  if (!(e.ctrlKey || e.metaKey) || e.altKey || isTypingTarget(e)) return
  // e.key follows the layout (AZERTY's Z); e.code catches layouts like Korean
  // 2-set, where e.key may come through as the Hangul letter.
  const k = /^[a-z]$/i.test(e.key) ? e.key.toLowerCase() : e.code === 'KeyZ' ? 'z' : e.code === 'KeyY' ? 'y' : ''
  let kind: 'undo' | 'redo' | null = null
  if (k === 'z') kind = e.shiftKey ? 'redo' : 'undo'
  else if (k === 'y' && !e.shiftKey && !e.metaKey) kind = 'redo'
  if (!kind) return
  e.preventDefault()
  void step(kind)
}

// The bulk endpoint caps one request at 2,000 messages; a grouped selection
// can widen past that, so undo sends the changed set in slices.
const BULK_MAX = 2000
async function inSlices(shas: string[], fn: (part: string[]) => Promise<unknown>) {
  for (let i = 0; i < shas.length; i += BULK_MAX) await fn(shas.slice(i, i + BULK_MAX))
}

/**
 * Records a bulk read/unread from its result: undo flips back only the
 * messages that changed, so mail that was already read stays read.
 */
export function recordBulkRead(action: 'read' | 'unread', r: BulkResult, label: string): UndoEntry | null {
  const shas = r.changed ?? []
  if (shas.length === 0) return null
  const back = action === 'read' ? 'unread' : 'read'
  const e: UndoEntry = {
    label,
    undo: () => inSlices(shas, (p) => api.bulkEmails(back, p)),
    redo: () => inSlices(shas, (p) => api.bulkEmails(action, p)),
  }
  recordUndo(e)
  return e
}

/** Records a bulk categorize: undo gives each message its own earlier category. */
export function recordBulkCategory(categoryId: number | null, r: BulkResult, label: string): UndoEntry | null {
  const groups: PriorCategory[] = r.previous ?? []
  const all = groups.flatMap((g) => g.sha256s)
  if (all.length === 0) return null
  const e: UndoEntry = {
    label,
    undo: async () => {
      for (const g of groups) await inSlices(g.sha256s, (p) => api.bulkSetCategory(p, g.category_id))
    },
    redo: () => inSlices(all, (p) => api.bulkSetCategory(p, categoryId)),
  }
  recordUndo(e)
  return e
}
