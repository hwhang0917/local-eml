import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { api, type Email } from '@/lib/api'
import { parseCategoryValue, useCategories } from '@/composables/useCategories'
import { recordUndo } from '@/lib/undo'

// Optimistic star/read/category writes shared by the library rows and the viewer:
// the row updates at once and is put back (with a toast) if the server refuses.
// Both resolve to whether the write stuck, so a list can drop a row that no
// longer matches its filter.
//
// Each change the person makes goes on the undo history (Ctrl+Z). Undo writes
// the old value back and sets it on the same row object; the open lists
// refetch on their own after an undo, for rows a filter had dropped.
export function useEmailActions() {
  const { t } = useI18n()
  const { byId, labelFor } = useCategories()

  function remember<K extends 'starred' | 'read' | 'category_id'>(e: Email, key: K, before: Email[K], after: Email[K], label: string, write: (v: Email[K]) => Promise<unknown>) {
    recordUndo({
      label,
      undo: async () => { await write(before); e[key] = before },
      redo: async () => { await write(after); e[key] = after },
    })
  }

  async function toggleStar(e: Email): Promise<boolean> {
    const next = !e.starred
    e.starred = next
    try {
      await api.setStarred(e.sha256, next)
      remember(e, 'starred', !next, next, t(next ? 'undo.starred' : 'undo.unstarred'), (v) => api.setStarred(e.sha256, !!v))
      return true
    } catch (err) {
      e.starred = !next
      toast.error(t('library.star_error'), { description: String(err) })
      return false
    }
  }

  /**
   * record: false for the viewer's own mark-as-read on open, which the person
   * didn't ask for and so shouldn't sit on the undo history.
   */
  async function toggleRead(e: Email, opts: { record?: boolean } = {}): Promise<boolean> {
    const next = !e.read
    e.read = next
    try {
      await api.setRead(e.sha256, next)
      if (opts.record !== false) {
        remember(e, 'read', !next, next, t(next ? 'undo.marked_read' : 'undo.marked_unread'), (v) => api.setRead(e.sha256, !!v))
      }
      return true
    } catch (err) {
      e.read = !next
      toast.error(t('library.read_error'), { description: String(err) })
      return false
    }
  }

  async function setCategory(e: Email, value: string): Promise<boolean> {
    const next = parseCategoryValue(value)
    const prev = e.category_id
    e.category_id = next ?? undefined
    try {
      await api.setCategory(e.sha256, next)
      if ((prev ?? null) !== next) {
        const label = next === null
          ? t('undo.category_cleared')
          : t('undo.category_set', { name: labelFor(byId.value.get(next)) })
        remember(e, 'category_id', prev, next ?? undefined, label, (v) => api.setCategory(e.sha256, v ?? null))
      }
      return true
    } catch (err) {
      e.category_id = prev
      toast.error(t('library.category_error'), { description: String(err) })
      return false
    }
  }

  return { toggleStar, toggleRead, setCategory }
}
