<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useDebounceFn, useEventListener, useStorage } from '@vueuse/core'
import {
  Archive, ChevronRight, FileArchive, FileText, Folder, FolderOpen, HardDrive, Inbox, Layers, Mail,
  ChevronDown, MailOpen, MessagesSquare, PanelLeftClose, Tag, Trash2, PanelLeftOpen, Paperclip, RotateCcw, Send, Signature, Star, UserRound, X,
} from '@lucide/vue'
import { TooltipContent, TooltipPortal, TooltipProvider, TooltipRoot, TooltipTrigger } from 'reka-ui'
import { api, quarantined, type BulkAction, type Email, type EmailState, type FolderTree, type IMAPProfile, type MailSource } from '@/lib/api'
import {
  displayPath, folderClause, folderNodes, isAccount, parseFolderSel, visibleNodes,
  type FolderNode, type FolderSel,
} from '@/lib/folders'
import { formatDateCompact, senderFullName } from '@/lib/format'
import { ignoreShortcut } from '@/lib/keys'
import { cn } from '@/lib/utils'
import { useReadTracking } from '@/composables/useReadTracking'
import { ANY_CATEGORY, NO_CATEGORY, parseCategoryValue, useCategories } from '@/composables/useCategories'
import { useRangeSelection } from '@/composables/useRangeSelection'
import { useSelectionExport, type ExportFormat } from '@/composables/useSelectionExport'
import { useSession } from '@/composables/useSession'
import ExportMenu from '@/components/ExportMenu.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import DeleteEmailsDialog from '@/components/DeleteEmailsDialog.vue'
import PromptDialog from '@/components/ui/PromptDialog.vue'
import FolderMenu from '@/components/FolderMenu.vue'
import { toast } from 'vue-sonner'
import { clauseValue, hasClause, meFilter, replaceClauses, searchesBeforeEmail, setMeFilter, toggleClause, type MeFilter, type SearchClause } from '@/lib/searchQuery'
import BeforeEmailNote from '@/components/BeforeEmailNote.vue'
import { TYPING_DEBOUNCE_MS } from '@/composables/useListQuery'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import CategoryMenu, { type CategoryOption } from '@/components/ui/CategoryMenu.vue'
import DateRangePicker from '@/components/ui/DateRangePicker.vue'
import SearchHelp from '@/components/SearchHelp.vue'
import SavedSearchMenu from '@/components/SavedSearchMenu.vue'
import { onMailSignal } from '@/composables/useMailEvents'
import { onUndoApplied, recordBulkCategory, recordBulkRead, undoAction } from '@/lib/undo'
import EmailDetail from '@/components/EmailDetail.vue'
import { flagIcon } from '@/lib/flagIcons'
import CategoryDot from '@/components/ui/CategoryDot.vue'

// The folder view (Settings > General > Mail layout): accounts and
// folders on the left, the chosen folder's mail in the middle, the open
// email on the right. The address keeps the folder (?f=), the search (?fq=)
// and the open email (?m=), so Back from the full page returns here.

const PAGE = 100

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { enabled: readTracking } = useReadTracking()
const { categories, byId: categoryById, labelFor, options: assignOptions, load: loadCategories } = useCategories()

const tree = ref<FolderTree | null>(null)
const treeError = ref('')
const items = ref<Email[]>([])
const total = ref(0)
const loading = ref(false)
const listError = ref('')

const sel = computed<FolderSel>(() => parseFolderSel(String(route.query.f ?? 'all')))
const fq = computed(() => String(route.query.fq ?? ''))
const openSha = computed(() => String(route.query.m ?? ''))

// Folded sections and folders, kept across visits. Keys: "s<id>" for an
// account section or a file row, "g-files" for the imported-files group,
// "f<id>" for a folder with subfolders.
const folded = useStorage<string[]>('folder-view-folded', [])
const foldedSet = computed(() => new Set(folded.value))
function isFolded(key: string) {
  return foldedSet.value.has(key)
}
function toggleFold(key: string) {
  folded.value = isFolded(key) ? folded.value.filter((k) => k !== key) : [...folded.value, key]
}

interface SourceView {
  src: MailSource
  root: FolderNode
  rows: FolderNode[]
}

function viewOf(src: MailSource): SourceView {
  const { root, children } = folderNodes(src)
  const foldedFolders = new Set(children.filter((n) => isFolded(`f${n.id}`)).map((n) => n.id))
  return { src, root, rows: visibleNodes(children, foldedFolders) }
}

const accounts = computed(() => (tree.value?.sources ?? []).filter(isAccount)
  .map(viewOf).sort((a, b) => a.src.name.localeCompare(b.src.name)))
const files = computed(() => (tree.value?.sources ?? []).filter((s) => !isAccount(s)).map(viewOf))
const hasRole = (role: 'inbox' | 'sent') =>
  (tree.value?.sources ?? []).some((s) => s.folders.some((f) => f.role === role))
const roleCount = (role: 'inbox' | 'sent') => {
  let total = 0
  let unread = 0
  for (const s of tree.value?.sources ?? []) {
    for (const f of s.folders) {
      if (f.role === role) {
        total += f.total
        unread += f.unread
      }
    }
  }
  return { total, unread }
}

function sourceName(src: MailSource) {
  if (src.label) return src.label
  return src.kind === 'upload' ? t('folders.uploads') : src.name
}

const kindIcon = {
  imap: Mail, s3: HardDrive, pst: FileArchive, mbox: FileText, zip: FileArchive, folder: Folder, upload: Layers,
} as const

function nodeIcon(n: FolderNode) {
  if (n.role === 'inbox') return Inbox
  if (n.role === 'sent') return Send
  return isFolded(`f${n.id}`) || !n.hasChildren ? Folder : FolderOpen
}

/**
 * A folder row counts its own mail, like the list it opens; folded, it
 * counts everything under it too, so nothing unread hides.
 */
function nodeBadge(n: FolderNode) {
  return badge(n.hasChildren && isFolded(`f${n.id}`) ? n : n.own)
}

/** The count beside a row: unread with read tracking on, else the total. */
function badge(c: { total: number, unread: number }) {
  if (readTracking.value) return c.unread > 0 ? { n: c.unread, strong: true } : null
  return c.total > 0 ? { n: c.total, strong: false } : null
}

const unsortedBadge = computed(() =>
  tree.value ? badge({ total: tree.value.unsorted, unread: tree.value.unsorted_unread }) : null)

// The sidebar can shrink to a rail of icons; hovering one names it.
const railMode = useStorage('folder-view-rail', false)

interface RailItem {
  key: string
  sel?: FolderSel
  icon?: unknown
  label?: string
  count?: { n: number, strong: boolean } | null
}

/**
 * The rail shows the same rows as the full sidebar, in the same order, and
 * follows the same folding; section headers become thin separators.
 */
const railItems = computed<RailItem[]>(() => {
  const out: RailItem[] = [{ key: 'all', sel: 'all', icon: Mail, label: t('folders.all_mail') }]
  if (hasRole('inbox')) out.push({ key: 'inbox', sel: 'inbox', icon: Inbox, label: t('folders.all_inboxes'), count: badge(roleCount('inbox')) })
  if (hasRole('sent')) out.push({ key: 'sent', sel: 'sent', icon: Send, label: t('folders.all_sent') })
  const source = (v: SourceView, open: boolean) => {
    const name = sourceName(v.src)
    out.push({ key: `s${v.src.id}`, sel: String(v.root.id) as FolderSel, icon: kindIcon[v.src.kind], label: name, count: badge(v.root) })
    if (!open) return
    for (const n of v.rows) {
      out.push({
        key: `f${n.id}`, sel: String(n.id) as FolderSel, icon: nodeIcon(n),
        label: `${name} › ${displayPath(v.src, n.path)}`, count: nodeBadge(n),
      })
    }
  }
  for (const v of accounts.value) {
    out.push({ key: `sep-s${v.src.id}` })
    source(v, !isFolded(`s${v.src.id}`))
  }
  if (files.value.length || (tree.value?.unsorted ?? 0) > 0) {
    out.push({ key: 'sep-files' })
    if (!isFolded('g-files')) {
      for (const v of files.value) source(v, !isFolded(`s${v.src.id}`))
      if (tree.value && tree.value.unsorted > 0) {
        out.push({ key: 'none', sel: 'none', icon: Archive, label: t('folders.unsorted'), count: unsortedBadge.value })
      }
    }
  }
  return out
})

// The list column's width as a share of the whole grid; the reading pane
// takes the rest. CSS clamps it so neither the list nor the email gets
// unusably narrow whatever the window size.
const LIST_DEFAULT = 30
const listPct = useStorage('folder-view-list-pct', LIST_DEFAULT)
const LIST_MIN = '18rem'
const PANE_MIN = '24rem'
const gridEl = ref<HTMLElement | null>(null)
const listSection = ref<HTMLElement | null>(null)
const gridColumns = computed(() => {
  const side = railMode.value ? '3.25rem' : 'max(13rem, 16%)'
  const list = `clamp(${LIST_MIN}, ${listPct.value}%, max(${LIST_MIN}, calc(100% - ${side} - ${PANE_MIN})))`
  return `${side} ${list} minmax(0, 1fr)`
})
const resizing = ref(false)

function clampPct(p: number) {
  return Math.round(Math.min(75, Math.max(10, p)) * 10) / 10
}
function startResize(ev: PointerEvent) {
  if (ev.button !== 0 || !gridEl.value || !listSection.value) return
  ev.preventDefault()
  const handle = ev.currentTarget as HTMLElement
  handle.setPointerCapture(ev.pointerId)
  resizing.value = true
  const gridW = gridEl.value.getBoundingClientRect().width
  const left = listSection.value.getBoundingClientRect().left
  const move = (e: PointerEvent) => { listPct.value = clampPct(((e.clientX - left) / gridW) * 100) }
  const up = () => {
    resizing.value = false
    // Store what CSS actually drew, so a drag past a limit doesn't leave a
    // value that later jumps when the window grows.
    if (listSection.value && gridEl.value) {
      listPct.value = clampPct((listSection.value.getBoundingClientRect().width / gridEl.value.getBoundingClientRect().width) * 100)
    }
    handle.removeEventListener('pointermove', move)
    handle.removeEventListener('pointerup', up)
    handle.removeEventListener('pointercancel', up)
  }
  handle.addEventListener('pointermove', move)
  handle.addEventListener('pointerup', up)
  handle.addEventListener('pointercancel', up)
}
function resizeKey(ev: KeyboardEvent) {
  const step = ev.shiftKey ? 5 : 1
  if (ev.key === 'ArrowLeft') listPct.value = clampPct(listPct.value - step)
  else if (ev.key === 'ArrowRight') listPct.value = clampPct(listPct.value + step)
  else if (ev.key === 'Home' || ev.key === 'Enter') listPct.value = LIST_DEFAULT
  else return
  ev.preventDefault()
  ev.stopPropagation()
}

const title = computed(() => {
  const s = sel.value
  if (s === 'all') return t('folders.all_mail')
  if (s === 'inbox') return t('folders.all_inboxes')
  if (s === 'sent') return t('folders.all_sent')
  if (s === 'none') return t('folders.unsorted')
  for (const src of tree.value?.sources ?? []) {
    const f = src.folders.find((x) => String(x.id) === s)
    if (f) return f.path ? `${sourceName(src)} › ${displayPath(src, f.path)}` : sourceName(src)
  }
  return ''
})

function selectFolder(s: FolderSel) {
  router.push({ query: { ...route.query, f: s === 'all' ? undefined : s, m: undefined } })
}

function openEmail(sha: string, folderId?: number) {
  // A message outside this list (another account's copy) opens in its own
  // folder, so the list and sidebar show where it is.
  if (folderId && sha && !items.value.some((e) => e.sha256 === sha)) {
    router.push({ query: { ...route.query, f: String(folderId), m: sha } })
    return
  }
  // replace: stepping through mail shouldn't fill the history.
  router.replace({ query: { ...route.query, m: sha || undefined } })
}

// --- search and filters ---
// The same search box and filter buttons as the classic Library, applied
// inside the chosen folder. As there, the buttons only write operators into
// the query (?fq=), so the box always shows the whole filter.
const searchInput = ref(fq.value)
let lastPushed: string | null = null
const pushSearch = useDebounceFn((v: string) => {
  lastPushed = v
  router.replace({ query: { ...route.query, fq: v || undefined, m: undefined } })
}, TYPING_DEBOUNCE_MS)
watch(searchInput, (v) => {
  if (v !== lastPushed) pushSearch(v)
})
watch(fq, (v) => {
  if (v !== searchInput.value) searchInput.value = v
})

/** Writes the query at once: a click is final, unlike typing. */
function setQuery(next: string) {
  lastPushed = next
  searchInput.value = next
  router.replace({ query: { ...route.query, fq: next || undefined, m: undefined } })
}

const searchEl = ref<InstanceType<typeof Input> | null>(null)
function searchInputEl(): HTMLInputElement | null {
  const el = (searchEl.value as { $el?: HTMLElement } | null)?.$el
  return el instanceof HTMLInputElement ? el : (el?.querySelector('input') ?? null)
}
function insertOperator(text: string) {
  const cur = searchInput.value.trimEnd()
  const complete = !text.endsWith(':')
  searchInput.value = (cur ? cur + ' ' : '') + text + (complete ? ' ' : '')
  requestAnimationFrame(() => {
    const el = searchInputEl()
    if (!el) return
    el.focus()
    el.setSelectionRange(el.value.length, el.value.length)
  })
}

const starredOnly = computed(() => hasClause(fq.value, 'is', 'starred'))
const unreadOnly = computed(() => hasClause(fq.value, 'is', 'unread'))
const meMode = computed(() => meFilter(fq.value))
const meOptions = computed<CategoryOption[]>(() => [
  { value: '', label: t('library.me.all') },
  { value: 'from', label: t('library.me.from') },
  { value: 'to', label: t('library.me.to') },
  { value: 'not_from', label: t('library.me.not_from') },
])
const ISO_DAY = /^\d{4}-\d{2}-\d{2}$/
const dayClause = (field: 'after' | 'until') => {
  const v = clauseValue(fq.value, field)
  return ISO_DAY.test(v) ? v : ''
}
const DATE_FIELDS = new Set(['after', 'until', 'before', 'on'])
function setDateRange(range: { from: string; to: string }) {
  const tokens = [range.from && `after:${range.from}`, range.to && `until:${range.to}`].filter(Boolean) as string[]
  setQuery(replaceClauses(fq.value, (c: SearchClause) => DATE_FIELDS.has(c.field), tokens))
}

const category = computed(() => {
  const v = clauseValue(fq.value, 'category').toLowerCase()
  if (!v) return ''
  if (v === NO_CATEGORY) return NO_CATEGORY
  const c = categories.value.find((x) => x.color === v || (x.name && x.name.toLowerCase() === v))
  return c ? String(c.id) : ''
})
const filterOptions = computed<CategoryOption[]>(() => [
  { value: ANY_CATEGORY, label: t('library.category_any') },
  ...assignOptions.value,
])
const filterLabel = computed(() => filterOptions.value.find((o) => o.value === (category.value || ANY_CATEGORY))?.label ?? '')
const filterColor = computed(() => filterOptions.value.find((o) => o.value === category.value)?.color)
function setCategoryFilter(v: string) {
  let token: string | null = null
  if (v === NO_CATEGORY) token = 'category:none'
  else if (v && v !== ANY_CATEGORY) {
    const c = categoryById.value.get(Number(v))
    token = c ? `category:${c.color}` : null
  }
  setQuery(replaceClauses(fq.value, (c) => c.field === 'category', token ? [token] : []))
}

// Shared with the classic Library: one conversation per row, newest message.
const groupThreads = useStorage('library-group-threads', true)
watch(groupThreads, () => loadList())

const filterBtn = 'inline-flex h-8 items-center gap-2 rounded-sm border border-hairline bg-pearl px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'

// --- loading ---
async function loadTree() {
  try {
    tree.value = await api.getFolders()
    treeError.value = ''
  } catch (err) {
    treeError.value = String(err)
  }
}

let listSeq = 0
// Selected rows (see the bulk actions below); declared before the first load.
const selected = ref(new Set<string>())
const rangeSel = useRangeSelection(selected, () => items.value.map((e) => e.sha256))

async function loadList(append = false) {
  const seq = ++listSeq
  loading.value = true
  listError.value = ''
  try {
    const q = [folderClause(sel.value), fq.value].filter(Boolean).join(' ')
    const res = await api.listEmails({
      q: q || undefined, sort: 'sent_at', order: 'desc', limit: PAGE, offset: append ? items.value.length : 0,
      group: groupThreads.value ? 'thread' : undefined,
    })
    if (seq !== listSeq) return
    items.value = append ? [...items.value, ...res.items] : res.items
    total.value = res.total
    // A selection outlives a refresh or "load more", but only for rows still listed.
    const listed = new Set(items.value.map((e) => e.sha256))
    for (const sha of selected.value) if (!listed.has(sha)) selected.value.delete(sha)
    // The open message is read by now, even if the list came after it.
    const open = items.value.find((e) => e.sha256 === openSha.value)
    if (open && readTracking.value) open.read = true
  } catch (err) {
    if (seq === listSeq) listError.value = String(err)
  } finally {
    if (seq === listSeq) loading.value = false
  }
}

// Another folder or search is another list: its selection starts empty.
watch([sel, fq, groupThreads], () => {
  selected.value.clear()
  rangeSel.resetAnchor()
})
watch([sel, fq], () => loadList(), { immediate: true })
onMounted(() => {
  void loadTree()
  void loadCategories()
})

// New mail from a sync or import: refresh counts and the list in place.
const off = onMailSignal(() => {
  void loadTree()
  void loadList()
})
onUnmounted(off)
// Undo and redo change read state and categories: refresh the same way.
onUnmounted(onUndoApplied(() => {
  void loadTree()
  void loadList()
}))

// Opening a message marks it read (EmailDetail does that on the server);
// mirror it in the row at once. The counts follow on onSaved, once the
// server has it: refetching here raced the write and kept the old badge.
watch(openSha, (sha) => {
  const row = items.value.find((e) => e.sha256 === sha)
  if (!row || row.read || !readTracking.value) return
  row.read = true
})

// A star, read, flag or category change in the pane: mirror it in the row at
// once, as the normal list does. A row just flagged stays listed, marked,
// until the list next loads, so the open message and the way back to
// un-flag it don't vanish under the pointer.
function onChanged(state: EmailState) {
  const row = items.value.find((e) => e.sha256 === state.sha256)
  if (row) Object.assign(row, state)
}

// Read state and spam/phishing (which hides a message from the library) move
// the folder counts; EmailDetail says so after the server write lands.
function onSaved() {
  void loadTree()
}

function onDeleted(sha: string) {
  const i = items.value.findIndex((e) => e.sha256 === sha)
  const next = items.value[i + 1] ?? items.value[i - 1]
  items.value = items.value.filter((e) => e.sha256 !== sha)
  total.value = Math.max(total.value - 1, 0)
  openEmail(next?.sha256 ?? '')
  void loadTree()
}

// --- keyboard: up/down (or j/k) move through the list ---
const listEl = ref<HTMLElement | null>(null)
function step(delta: number) {
  if (items.value.length === 0) return
  const i = items.value.findIndex((e) => e.sha256 === openSha.value)
  const j = i < 0 ? 0 : Math.min(Math.max(i + delta, 0), items.value.length - 1)
  const target = items.value[j]
  if (!target || target.sha256 === openSha.value) return
  openEmail(target.sha256)
  void nextTick(() => listEl.value?.querySelector(`[data-sha="${target.sha256}"]`)?.scrollIntoView({ block: 'nearest' }))
}
useEventListener(window, 'keydown', (e: KeyboardEvent) => {
  if (ignoreShortcut(e)) return
  if (e.key === '/') {
    e.preventDefault()
    searchInputEl()?.focus()
    return
  }
  if (e.key === 'x' || e.key === 'X') {
    // Select the open row; shift+x extends from the last toggled row.
    if (openSha.value && items.value.some((r) => r.sha256 === openSha.value)) toggleSelected(openSha.value, e)
    return
  }
  if (e.key === 'Escape' && selected.value.size) {
    selected.value.clear()
    return
  }
  if (e.key === 'ArrowDown' || e.key === 'j') {
    e.preventDefault()
    step(1)
  } else if (e.key === 'ArrowUp' || e.key === 'k') {
    e.preventDefault()
    step(-1)
  }
})

function rowName(e: Email) {
  // In a sent folder the other side is the recipient.
  if (isSentView.value && e.to.length) return '→ ' + senderFullName(e.to[0])
  return senderFullName(e.from)
}
const isSentView = computed(() => {
  if (sel.value === 'sent') return true
  for (const src of tree.value?.sources ?? []) {
    const f = src.folders.find((x) => String(x.id) === sel.value)
    if (f) return f.role === 'sent'
  }
  return false
})

// --- selection and bulk actions, as in the classic list ---
// Keyed by sha over the loaded rows. With conversations grouped a row stands
// for its conversation, and the server widens each action to every member.
const allSelected = computed(() => items.value.length > 0 && items.value.every((e) => selected.value.has(e.sha256)))
const someSelected = computed(() => selected.value.size > 0 && !allSelected.value)
const selectionHasThreads = computed(
  () => groupThreads.value && items.value.some((e) => selected.value.has(e.sha256) && (e.thread_count ?? 0) > 1),
)
const bulkBusy = ref(false)
const deleteConfirmOpen = ref(false)
const { canDeleteMail: canDelete } = useSession()
const exporter = useSelectionExport()
const bulkBtn = 'inline-flex h-7 items-center gap-1 rounded-sm border border-hairline bg-pearl px-2 text-xs '
  + 'text-foreground hover:bg-accent disabled:opacity-50 disabled:pointer-events-none '
  + 'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'

function toggleSelected(sha: string, ev?: { shiftKey?: boolean }) {
  rangeSel.toggle(sha, ev)
}
// The box has flipped itself before this runs; after a range it may disagree
// with the state the range gave it, so put it back in line.
function onRowCheckboxClick(sha: string, ev: MouseEvent) {
  toggleSelected(sha, ev)
  const el = ev.currentTarget as HTMLInputElement
  el.checked = selected.value.has(sha)
}
// Clicking the row itself opens it; with shift it selects a range instead,
// and ctrl/cmd toggles just that row, as in desktop mail apps. A shift+click
// with no earlier pick ranges from the email that is open.
function onRowClick(sha: string, ev: MouseEvent) {
  if (ev.shiftKey) {
    const open = openSha.value
    if (rangeSel.anchor.value === null && open && open !== sha && items.value.some((e) => e.sha256 === open)) {
      selected.value.add(open)
      rangeSel.anchor.value = open
    }
    toggleSelected(sha, ev)
    return
  }
  if (ev.ctrlKey || ev.metaKey) {
    toggleSelected(sha)
    return
  }
  openEmail(sha)
}
function toggleSelectLoaded() {
  if (allSelected.value) selected.value.clear()
  else for (const e of items.value) selected.value.add(e.sha256)
}
function exportSelected(format: ExportFormat) {
  void exporter.run(format, { kind: 'selection', shas: [...selected.value], threads: groupThreads.value }, items.value)
}

// After a bulk change, refetch the list and the counts; if the open email
// went away (deleted, or filtered out), close the reading pane.
async function afterBulk() {
  selected.value.clear()
  await Promise.all([loadList(), loadTree()])
  if (openSha.value && !items.value.some((e) => e.sha256 === openSha.value)) openEmail('')
}
async function runBulk(action: BulkAction) {
  const shas = [...selected.value]
  if (shas.length === 0 || bulkBusy.value) return
  bulkBusy.value = true
  try {
    const r = await api.bulkEmails(action, shas, groupThreads.value)
    const label = t(`library.bulk_${action}_done`, { count: r.affected }, r.affected)
    const entry = recordBulkRead(action, r, label)
    toast.success(label, entry ? { action: undoAction(entry) } : undefined)
    await afterBulk()
  } catch (err) {
    toast.error(t('library.bulk_error'), { description: String(err) })
  } finally {
    bulkBusy.value = false
  }
}
async function bulkDelete(block: boolean) {
  const shas = [...selected.value]
  if (shas.length === 0 || bulkBusy.value) return
  bulkBusy.value = true
  try {
    const r = await api.bulkDelete(shas, block, groupThreads.value)
    toast.success(t('library.bulk_delete_done', { count: r.affected }, r.affected))
    await afterBulk()
  } catch (err) {
    toast.error(t('library.bulk_error'), { description: String(err) })
  } finally {
    bulkBusy.value = false
  }
}
async function bulkSetCategory(value: string) {
  const shas = [...selected.value]
  if (shas.length === 0 || bulkBusy.value) return
  const id = parseCategoryValue(value)
  bulkBusy.value = true
  try {
    const r = await api.bulkSetCategory(shas, id, groupThreads.value)
    const label = id === null
      ? t('library.bulk_category_cleared', { count: r.affected }, r.affected)
      : t('library.bulk_category_done', { count: r.affected, name: labelFor(categoryById.value.get(id)) }, r.affected)
    const entry = recordBulkCategory(id, r, label)
    toast.success(label, entry ? { action: undoAction(entry) } : undefined)
    await afterBulk()
  } catch (err) {
    toast.error(t('library.bulk_error'), { description: String(err) })
  } finally {
    bulkBusy.value = false
  }
}

// --- the ⋯ menu on a folder, account or file (and on the list header) ---
// Its actions take everything the list shows for that folder, however many
// messages, not just the loaded rows; read, unread and category go on the
// undo history like any bulk action. Rename and delete only change the
// library's bookkeeping: the imported file and the mail server stay as they
// are.
interface MenuTarget {
  /** The folder id; a source's top folder stands for the whole source. */
  id: number
  name: string
  /** The name the source gives it, which an empty rename goes back to. */
  original: string
  /** Everything a delete removes: the folder and its subfolders. */
  total: number
  src: MailSource
}
const menuKey = ref<string | null>(null)
const menuBusy = ref(false)
function menuOpen(key: string) {
  return menuKey.value === key
}
function setMenuOpen(key: string, open: boolean) {
  if (open) menuKey.value = key
  else if (menuKey.value === key) menuKey.value = null
}
function sourceTarget(v: SourceView): MenuTarget {
  const original = v.src.kind === 'upload' ? t('folders.uploads') : v.src.name
  return { id: v.root.id, name: sourceName(v.src), original, total: v.root.total, src: v.src }
}
function nodeTarget(v: SourceView, n: FolderNode): MenuTarget {
  return { id: n.id, name: n.name, original: n.original, total: n.total, src: v.src }
}
/** The menu for the folder the list shows, if it is one folder. */
const headerTarget = computed<MenuTarget | null>(() => {
  const s = sel.value
  if (!/^\d+$/.test(s)) return null
  for (const src of tree.value?.sources ?? []) {
    if (!src.folders.some((f) => String(f.id) === s)) continue
    const v = viewOf(src)
    if (String(v.root.id) === s) return sourceTarget(v)
    const n = folderNodes(src).children.find((x) => String(x.id) === s)
    return n ? nodeTarget(v, n) : null
  }
  return null
})
function menuHandlers(m: MenuTarget) {
  return {
    read: () => folderRead(m, 'read'),
    unread: () => folderRead(m, 'unread'),
    category: (v: string) => folderCategory(m, v),
    export: (f: ExportFormat) => folderExport(m, f),
    rename: () => askRename(m),
    delete: () => askDelete(m),
  }
}
// A mail account's folders can go unless a saved account still syncs it in
// the background, which would download the mail straight back.
function deleteBlocked(m: MenuTarget) {
  return savedAccountFor(m)?.sync_enabled ? t('folders.menu.delete_account') : ''
}

// Where an account's saved connection lives on the Import page, for the
// link under the greyed-out delete. Saved accounts are matched by the name
// the importer gives the source (the username, plus @host without an @).
const savedAccounts = ref<IMAPProfile[]>([])
onMounted(async () => {
  try {
    savedAccounts.value = await api.listIMAPProfiles()
  } catch {
    /* no link then; the note still says where to go */
  }
})
const AUTH_TAB: Record<string, string> = { password: 'imap', microsoft: 'outlook', google: 'gmail' }
function savedAccountFor(m: MenuTarget): IMAPProfile | undefined {
  if (m.src.kind !== 'imap') return undefined
  const name = m.src.name.toLowerCase()
  return savedAccounts.value.find((x) => {
    const user = x.username.toLowerCase()
    return name === user || name === `${user}@${x.host.toLowerCase()}`
  })
}
function accountLink(m: MenuTarget): string {
  const p = savedAccountFor(m)
  return p ? `/import?tab=${AUTH_TAB[p.auth || 'password']}&account=${p.id}` : ''
}

async function afterFolderChange() {
  await Promise.all([loadList(), loadTree()])
  if (openSha.value && !items.value.some((e) => e.sha256 === openSha.value)) openEmail('')
}
async function folderRead(m: MenuTarget, action: 'read' | 'unread') {
  if (menuBusy.value) return
  menuBusy.value = true
  try {
    const r = await api.bulkFolder(m.id, action)
    const label = t(`folders.menu.${action}_done`, { count: r.affected, name: m.name }, r.affected)
    const entry = recordBulkRead(action, r, label)
    toast.success(label, entry ? { action: undoAction(entry) } : undefined)
    await afterFolderChange()
  } catch (err) {
    toast.error(t('library.bulk_error'), { description: String(err) })
  } finally {
    menuBusy.value = false
  }
}
async function folderCategory(m: MenuTarget, value: string) {
  if (menuBusy.value) return
  const id = parseCategoryValue(value)
  menuBusy.value = true
  try {
    const r = await api.bulkFolder(m.id, 'category', id)
    const label = id === null
      ? t('library.bulk_category_cleared', { count: r.affected }, r.affected)
      : t('library.bulk_category_done', { count: r.affected, name: labelFor(categoryById.value.get(id)) }, r.affected)
    const entry = recordBulkCategory(id, r, label)
    toast.success(label, entry ? { action: undoAction(entry) } : undefined)
    await afterFolderChange()
  } catch (err) {
    toast.error(t('library.bulk_error'), { description: String(err) })
  } finally {
    menuBusy.value = false
  }
}
function folderExport(m: MenuTarget, format: ExportFormat) {
  // Own mail, as the list shows it when the folder is picked.
  void exporter.run(format, { kind: 'search', q: `folder:${m.id}`, total: m.total })
}

const renameTarget = ref<MenuTarget | null>(null)
const renameOpen = ref(false)
function askRename(m: MenuTarget) {
  renameTarget.value = m
  renameOpen.value = true
}
async function doRename(value: string) {
  const m = renameTarget.value
  if (!m) return
  menuBusy.value = true
  try {
    // Typing the original name back clears the label.
    await api.renameFolder(m.id, value === m.original ? '' : value)
    renameOpen.value = false
    await loadTree()
  } catch (err) {
    toast.error(t('folders.menu.rename_failed'), { description: String(err) })
  } finally {
    menuBusy.value = false
  }
}

const deleteTarget = ref<MenuTarget | null>(null)
const folderDeleteOpen = ref(false)
function askDelete(m: MenuTarget) {
  deleteTarget.value = m
  folderDeleteOpen.value = true
}
async function doDelete() {
  const m = deleteTarget.value
  if (!m || menuBusy.value) return
  menuBusy.value = true
  try {
    const r = await api.deleteFolder(m.id)
    toast.success(t('folders.menu.delete_done', { count: r.deleted, name: m.name }, r.deleted),
      r.kept ? { description: t('folders.menu.delete_kept', { count: r.kept }, r.kept) } : undefined)
    await loadTree()
    // A list still showing a folder that is gone would stay empty: go back to
    // all mail. Otherwise refresh it, since some of its mail may be gone.
    if (/^\d+$/.test(sel.value) && headerTarget.value === null) selectFolder('all')
    else await afterFolderChange()
  } catch (err) {
    toast.error(t('folders.menu.delete_failed'), { description: String(err) })
  } finally {
    menuBusy.value = false
  }
}

const rowBtn = 'flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'
// Dark: #2997ff on its own 10% tint is only 4.1:1, so the text goes white there.
const rowOn = 'forced-selected bg-primary/10 text-primary font-medium hover:bg-primary/15 dark:text-foreground'
</script>

<template>
  <div class="flex h-[calc(100dvh-2.75rem-2rem)] min-h-[32rem] flex-col gap-3" data-testid="folder-view">
  <div class="flex flex-wrap items-center gap-3">
    <div class="relative w-full max-w-md">
      <Input
        ref="searchEl"
        v-model="searchInput"
        type="search"
        :placeholder="t('folders.search')"
        :aria-label="t('folders.search')"
        class="w-full pr-16 [&::-webkit-search-cancel-button]:appearance-none"
      />
      <div class="absolute right-2 top-1/2 flex -translate-y-1/2 items-center gap-0.5">
        <button
          v-if="searchInput"
          type="button"
          :aria-label="t('library.clear_search')"
          :title="t('library.clear_search')"
          class="inline-flex h-6 w-6 items-center justify-center rounded-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          @click="setQuery('')"
        >
          <X class="h-4 w-4" />
        </button>
        <SearchHelp @insert="insertOperator" />
      </div>
    </div>
    <Button
      variant="outline"
      size="sm"
      :aria-pressed="starredOnly"
      :title="t('library.starred')"
      :class="starredOnly ? 'text-amber-500 border-amber-500' : ''"
      @click="setQuery(toggleClause(fq, 'is', 'starred'))"
    >
      <Star class="h-4 w-4" :fill="starredOnly ? 'currentColor' : 'none'" />
      <span class="sr-only">{{ t('library.starred') }}</span>
    </Button>
    <Button
      v-if="readTracking"
      variant="outline"
      size="sm"
      :aria-pressed="unreadOnly"
      :title="t('library.unread')"
      :class="unreadOnly ? 'text-primary border-primary' : ''"
      @click="setQuery(toggleClause(fq, 'is', 'unread'))"
    >
      <Mail class="h-4 w-4" />
      <span class="sr-only">{{ t('library.unread') }}</span>
    </Button>
    <CategoryMenu :model-value="meMode" :options="meOptions" @select="(v) => setQuery(setMeFilter(fq, v as MeFilter))">
      <template #trigger>
        <button type="button" :class="[filterBtn, meMode ? 'text-primary border-primary' : 'text-muted-foreground']" :title="meMode ? t(`library.me.${meMode}`) : t('library.me.button')">
          <UserRound class="h-4 w-4" />
          <span v-if="meMode">{{ t(`library.me.${meMode}`) }}</span>
          <span v-else class="sr-only">{{ t('library.me.button') }}</span>
        </button>
      </template>
    </CategoryMenu>
    <DateRangePicker :from="dayClause('after')" :to="dayClause('until')" @change="setDateRange" />
    <CategoryMenu :model-value="category || ANY_CATEGORY" :options="filterOptions" @select="setCategoryFilter">
      <template #trigger>
        <button type="button" :class="[filterBtn, category ? 'text-foreground' : 'text-muted-foreground']" :title="filterLabel">
          <CategoryDot v-if="category" :color="filterColor" :name="filterLabel" />
          <Tag v-else class="h-4 w-4" />
          <span :class="category ? '' : 'sr-only'">{{ filterLabel }}</span>
        </button>
      </template>
    </CategoryMenu>
    <Button variant="outline" size="sm" :disabled="!fq" :title="t('library.reset')" @click="setQuery('')">
      <RotateCcw class="h-4 w-4" />
      <span class="sr-only">{{ t('library.reset') }}</span>
    </Button>
    <SavedSearchMenu :query="fq" label-class="sr-only" @apply="setQuery" />
    <button
      type="button"
      :aria-pressed="groupThreads"
      :title="t('library.group_threads')"
      :aria-label="t('library.group_threads')"
      :class="['ml-auto inline-flex h-8 w-8 items-center justify-center rounded-sm border',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
        groupThreads ? 'border-primary-solid bg-primary-solid text-primary-foreground' : 'border-hairline bg-pearl text-muted-foreground hover:text-foreground']"
      @click="groupThreads = !groupThreads"
    >
      <MessagesSquare class="h-4 w-4" />
    </button>
  </div>
  <div
    class="grid min-h-0 flex-1 overflow-hidden rounded-xl border bg-card"
    ref="gridEl"
    :style="{ gridTemplateColumns: gridColumns }"
  >
    <!-- 1a. Collapsed: one icon per row, named on hover -->
    <TooltipProvider v-if="railMode" :delay-duration="150">
      <nav class="flex flex-col items-center gap-0.5 overflow-y-auto border-r bg-muted/40 py-2" :aria-label="t('folders.sidebar')" data-testid="folder-rail">
        <button
          type="button"
          class="mb-1 rounded-md p-2 text-muted-foreground hover:bg-accent hover:text-foreground"
          :aria-label="t('folders.expand')"
          :title="t('folders.expand')"
          @click="railMode = false"
        >
          <PanelLeftOpen class="h-4 w-4" />
        </button>
        <template v-for="r in railItems" :key="r.key">
          <hr v-if="!r.sel" class="my-1 w-6 border-border" />
          <TooltipRoot v-else>
            <TooltipTrigger as-child>
              <button
                type="button"
                :class="cn('relative rounded-md p-2 text-muted-foreground hover:bg-accent hover:text-foreground',
                  sel === r.sel && 'forced-selected bg-primary/10 text-primary hover:bg-primary/15 hover:text-primary dark:text-foreground dark:hover:text-foreground')"
                :aria-label="r.count ? `${r.label} (${r.count.n})` : r.label"
                :aria-current="sel === r.sel ? 'true' : undefined"
                @click="selectFolder(r.sel!)"
              >
                <component :is="r.icon" class="h-4 w-4" />
                <span v-if="r.count?.strong" class="absolute right-1 top-1 h-1.5 w-1.5 rounded-full bg-primary" />
              </button>
            </TooltipTrigger>
            <TooltipPortal>
              <TooltipContent side="right" :side-offset="6" class="z-50 flex items-center gap-2 rounded-md border border-hairline bg-background px-2 py-1 text-xs text-foreground shadow-lg">
                <span>{{ r.label }}</span>
                <span v-if="r.count" :class="['tabular-nums', r.count.strong ? 'font-semibold text-primary' : 'text-muted-foreground']">{{ r.count.n }}</span>
              </TooltipContent>
            </TooltipPortal>
          </TooltipRoot>
        </template>
      </nav>
    </TooltipProvider>
    <!-- 1. Accounts and folders -->
    <nav v-else class="overflow-y-auto border-r bg-muted/40 p-2" :aria-label="t('folders.sidebar')">
      <p v-if="treeError" class="p-2 text-sm text-destructive">{{ treeError }}</p>

      <div class="mb-2 space-y-0.5">
        <div class="flex items-center gap-1">
          <button type="button" :class="cn(rowBtn, sel === 'all' && rowOn)" @click="selectFolder('all')">
            <Mail class="h-4 w-4 shrink-0" /><span class="truncate">{{ t('folders.all_mail') }}</span>
          </button>
          <button
            type="button"
            class="shrink-0 rounded-md p-1.5 text-muted-foreground hover:bg-accent hover:text-foreground"
            :aria-label="t('folders.collapse')"
            :title="t('folders.collapse')"
            data-testid="folder-collapse"
            @click="railMode = true"
          >
            <PanelLeftClose class="h-4 w-4" />
          </button>
        </div>
        <button v-if="hasRole('inbox')" type="button" :class="cn(rowBtn, sel === 'inbox' && rowOn)" @click="selectFolder('inbox')">
          <Inbox class="h-4 w-4 shrink-0" /><span class="truncate">{{ t('folders.all_inboxes') }}</span>
          <span v-if="badge(roleCount('inbox'))" :class="['ml-auto shrink-0 text-xs tabular-nums', badge(roleCount('inbox'))!.strong ? 'font-semibold text-primary' : 'text-muted-foreground']">{{ badge(roleCount('inbox'))!.n }}</span>
        </button>
        <button v-if="hasRole('sent')" type="button" :class="cn(rowBtn, sel === 'sent' && rowOn)" @click="selectFolder('sent')">
          <Send class="h-4 w-4 shrink-0" /><span class="truncate">{{ t('folders.all_sent') }}</span>
        </button>
      </div>

      <!-- One foldable section per account -->
      <section v-for="v in accounts" :key="v.src.id" class="mb-1" data-testid="folder-account">
        <div class="group/row relative flex items-center" @contextmenu.prevent="setMenuOpen(`m${v.root.id}`, true)">
          <button
            type="button"
            class="flex min-w-0 flex-1 items-center gap-1 rounded-md py-1.5 pl-1 pr-8 text-xs font-medium text-muted-foreground hover:text-foreground"
            :aria-expanded="!isFolded(`s${v.src.id}`)"
            @click="toggleFold(`s${v.src.id}`)"
          >
            <ChevronRight :class="['h-3.5 w-3.5 shrink-0 transition-transform motion-reduce:transition-none', isFolded(`s${v.src.id}`) ? '' : 'rotate-90']" />
            <component :is="kindIcon[v.src.kind]" class="h-3.5 w-3.5 shrink-0" />
            <span class="truncate" :title="v.src.name">{{ sourceName(v.src) }}</span>
            <span
              v-if="isFolded(`s${v.src.id}`) && badge(v.root)"
              :class="['ml-auto shrink-0 pl-1 tabular-nums', badge(v.root)!.strong ? 'font-semibold text-primary' : '']"
            >{{ badge(v.root)!.n }}</span>
          </button>
          <span class="absolute right-1 top-1/2 -translate-y-1/2">
            <FolderMenu
              :name="sourceTarget(v).name" :read-tracking="readTracking" :categories="assignOptions" :can-delete="canDelete"
              :delete-blocked="deleteBlocked(sourceTarget(v))" :delete-link="accountLink(sourceTarget(v))" :disabled="menuBusy"
              :open="menuOpen(`m${sourceTarget(v).id}`)" @update:open="(o: boolean) => setMenuOpen(`m${sourceTarget(v).id}`, o)"
              v-on="menuHandlers(sourceTarget(v))"
            />
          </span>
        </div>
        <div v-show="!isFolded(`s${v.src.id}`)" class="space-y-0.5">
          <!-- Mail at the account's own top (an S3 prefix's root) -->
          <button
            v-if="v.root.total - v.rows.reduce((n, r) => n + (r.depth === 0 ? r.total : 0), 0) > 0"
            type="button" :class="cn(rowBtn, sel === String(v.root.id) && rowOn)" @click="selectFolder(`${v.root.id}`)"
          >
            <Folder class="h-4 w-4 shrink-0" /><span class="truncate">{{ t('folders.everything_in', { name: sourceName(v.src) }) }}</span>
          </button>
          <div
            v-for="n in v.rows" :key="n.id" class="group/row relative flex items-center" :style="{ paddingLeft: `${n.depth * 0.9}rem` }"
            @contextmenu.prevent="setMenuOpen(`m${n.id}`, true)"
          >
            <button
              v-if="n.hasChildren"
              type="button"
              class="-ml-1 inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:text-foreground"
              :aria-label="t('folders.toggle')"
              :aria-expanded="!isFolded(`f${n.id}`)"
              @click="toggleFold(`f${n.id}`)"
            >
              <ChevronRight :class="['h-3 w-3 transition-transform motion-reduce:transition-none', isFolded(`f${n.id}`) ? '' : 'rotate-90']" />
            </button>
            <span v-else class="w-5 shrink-0" />
            <button type="button" :class="cn(rowBtn, sel === String(n.id) && rowOn)" :data-folder="n.path" @click="selectFolder(`${n.id}`)">
              <component :is="nodeIcon(n)" class="h-4 w-4 shrink-0" />
              <span class="truncate" :title="n.path">{{ n.name }}</span>
              <span v-if="nodeBadge(n)" :class="['ml-auto shrink-0 text-xs tabular-nums group-hover/row:opacity-0 group-focus-within/row:opacity-0 pointer-coarse:opacity-0', menuOpen(`m${n.id}`) && 'opacity-0', nodeBadge(n)!.strong ? 'font-semibold text-primary' : 'text-muted-foreground']">{{ nodeBadge(n)!.n }}</span>
            </button>
            <span class="absolute right-1 top-1/2 -translate-y-1/2">
              <FolderMenu
                :name="nodeTarget(v, n).name" :read-tracking="readTracking" :categories="assignOptions" :can-delete="canDelete"
                :delete-blocked="deleteBlocked(nodeTarget(v, n))" :delete-link="accountLink(nodeTarget(v, n))" :disabled="menuBusy"
                :open="menuOpen(`m${nodeTarget(v, n).id}`)" @update:open="(o: boolean) => setMenuOpen(`m${nodeTarget(v, n).id}`, o)"
                v-on="menuHandlers(nodeTarget(v, n))"
              />
            </span>
          </div>
        </div>
      </section>

      <!-- Imported files: one row per file, its folders under it -->
      <section v-if="files.length || (tree?.unsorted ?? 0) > 0" class="mt-1">
        <button
          type="button"
          class="flex w-full items-center gap-1 rounded-md px-1 py-1.5 text-xs font-medium text-muted-foreground hover:text-foreground"
          :aria-expanded="!isFolded('g-files')"
          @click="toggleFold('g-files')"
        >
          <ChevronRight :class="['h-3.5 w-3.5 shrink-0 transition-transform motion-reduce:transition-none', isFolded('g-files') ? '' : 'rotate-90']" />
          <span class="truncate">{{ t('folders.imported_files') }}</span>
        </button>
        <div v-show="!isFolded('g-files')" class="space-y-0.5">
          <template v-for="v in files" :key="v.src.id">
            <div class="group/row relative flex items-center" @contextmenu.prevent="setMenuOpen(`m${v.root.id}`, true)">
              <button
                v-if="v.rows.length"
                type="button"
                class="-ml-1 inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:text-foreground"
                :aria-label="t('folders.toggle')"
                :aria-expanded="!isFolded(`s${v.src.id}`)"
                @click="toggleFold(`s${v.src.id}`)"
              >
                <ChevronRight :class="['h-3 w-3 transition-transform motion-reduce:transition-none', isFolded(`s${v.src.id}`) ? '' : 'rotate-90']" />
              </button>
              <span v-else class="w-5 shrink-0" />
              <button type="button" :class="cn(rowBtn, sel === String(v.root.id) && rowOn)" @click="selectFolder(`${v.root.id}`)">
                <component :is="kindIcon[v.src.kind]" class="h-4 w-4 shrink-0" />
                <span class="truncate" :title="v.src.name">{{ sourceName(v.src) }}</span>
                <span v-if="badge(v.root)" :class="['ml-auto shrink-0 text-xs tabular-nums group-hover/row:opacity-0 group-focus-within/row:opacity-0 pointer-coarse:opacity-0', menuOpen(`m${v.root.id}`) && 'opacity-0', badge(v.root)!.strong ? 'font-semibold text-primary' : 'text-muted-foreground']">{{ badge(v.root)!.n }}</span>
              </button>
              <span class="absolute right-1 top-1/2 -translate-y-1/2">
                <FolderMenu
                  :name="sourceTarget(v).name" :read-tracking="readTracking" :categories="assignOptions" :can-delete="canDelete"
                  :delete-blocked="deleteBlocked(sourceTarget(v))" :delete-link="accountLink(sourceTarget(v))" :disabled="menuBusy"
                  :open="menuOpen(`m${sourceTarget(v).id}`)" @update:open="(o: boolean) => setMenuOpen(`m${sourceTarget(v).id}`, o)"
                  v-on="menuHandlers(sourceTarget(v))"
                />
              </span>
            </div>
            <template v-if="!isFolded(`s${v.src.id}`)">
              <div
                v-for="n in v.rows" :key="n.id" class="group/row relative flex items-center" :style="{ paddingLeft: `${(n.depth + 1) * 0.9}rem` }"
                @contextmenu.prevent="setMenuOpen(`m${n.id}`, true)"
              >
                <button
                  v-if="n.hasChildren"
                  type="button"
                  class="-ml-1 inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:text-foreground"
                  :aria-label="t('folders.toggle')"
                  :aria-expanded="!isFolded(`f${n.id}`)"
                  @click="toggleFold(`f${n.id}`)"
                >
                  <ChevronRight :class="['h-3 w-3 transition-transform motion-reduce:transition-none', isFolded(`f${n.id}`) ? '' : 'rotate-90']" />
                </button>
                <span v-else class="w-5 shrink-0" />
                <button type="button" :class="cn(rowBtn, sel === String(n.id) && rowOn)" :data-folder="n.path" @click="selectFolder(`${n.id}`)">
                  <component :is="nodeIcon(n)" class="h-4 w-4 shrink-0" />
                  <span class="truncate" :title="n.path">{{ n.name }}</span>
                  <span v-if="nodeBadge(n)" :class="['ml-auto shrink-0 text-xs tabular-nums group-hover/row:opacity-0 group-focus-within/row:opacity-0 pointer-coarse:opacity-0', menuOpen(`m${n.id}`) && 'opacity-0', nodeBadge(n)!.strong ? 'font-semibold text-primary' : 'text-muted-foreground']">{{ nodeBadge(n)!.n }}</span>
                </button>
                <span class="absolute right-1 top-1/2 -translate-y-1/2">
                  <FolderMenu
                    :name="nodeTarget(v, n).name" :read-tracking="readTracking" :categories="assignOptions" :can-delete="canDelete"
                    :delete-blocked="deleteBlocked(nodeTarget(v, n))" :delete-link="accountLink(nodeTarget(v, n))" :disabled="menuBusy"
                    :open="menuOpen(`m${nodeTarget(v, n).id}`)" @update:open="(o: boolean) => setMenuOpen(`m${nodeTarget(v, n).id}`, o)"
                    v-on="menuHandlers(nodeTarget(v, n))"
                  />
                </span>
              </div>
            </template>
          </template>
          <button
            v-if="tree && tree.unsorted > 0"
            type="button"
            :class="cn(rowBtn, 'pl-[1.375rem]', sel === 'none' && rowOn)"
            :title="t('folders.unsorted_help')"
            data-testid="folder-unsorted"
            @click="selectFolder('none')"
          >
            <Archive class="h-4 w-4 shrink-0" /><span class="truncate">{{ t('folders.unsorted') }}</span>
            <span v-if="unsortedBadge" :class="['ml-auto shrink-0 text-xs tabular-nums', unsortedBadge.strong ? 'font-semibold text-primary' : 'text-muted-foreground']">
              {{ unsortedBadge.n }}
            </span>
          </button>
        </div>
      </section>
    </nav>

    <!-- 2. The folder's mail -->
    <section ref="listSection" class="relative flex min-h-0 flex-col border-r" :aria-label="title">
      <!-- Drag to resize the list against the reading pane; double-click resets -->
      <div
        role="separator"
        aria-orientation="vertical"
        tabindex="0"
        :aria-label="t('folders.resize')"
        :title="t('folders.resize')"
        :aria-valuenow="Math.round(listPct)"
        aria-valuemin="10"
        aria-valuemax="75"
        :class="['group absolute -right-1.5 top-0 z-10 h-full w-3 cursor-col-resize touch-none select-none focus-visible:outline-none']"
        data-testid="folder-resize"
        @pointerdown="startResize"
        @dblclick="listPct = LIST_DEFAULT"
        @keydown="resizeKey"
      >
        <span :class="['absolute inset-y-0 left-1/2 w-0.5 -translate-x-1/2 transition-colors motion-reduce:transition-none group-hover:bg-primary/50 group-focus-visible:bg-primary', resizing && 'bg-primary']" />
      </div>
      <header class="flex min-h-[4.25rem] items-center gap-3 border-b py-2 pl-4 pr-3">
        <input
          type="checkbox"
          class="h-4 w-4 shrink-0 cursor-pointer accent-primary disabled:cursor-default"
          :checked="allSelected"
          :indeterminate="someSelected"
          :disabled="items.length === 0"
          :aria-label="t('folders.select_loaded')"
          :title="t('folders.select_loaded')"
          data-testid="folder-select-all"
          @change="toggleSelectLoaded"
        />
        <!-- With a selection, the folder name gives way to the actions on it -->
        <div v-if="selected.size" role="toolbar" :aria-label="t('library.bulk_actions')" class="flex min-w-0 flex-1 flex-wrap items-center gap-1.5" data-testid="folder-bulk">
          <span class="mr-auto whitespace-nowrap text-sm font-medium tabular-nums" :title="selectionHasThreads ? t('library.selected_threads_hint') : undefined">
            {{ t('library.selected_count', { count: selected.size }) }}
          </span>
          <template v-if="readTracking">
            <button type="button" :class="bulkBtn" :disabled="bulkBusy" :title="t('library.bulk_mark_read')" :aria-label="t('library.bulk_mark_read')" @click="runBulk('read')">
              <MailOpen class="h-3.5 w-3.5" />
            </button>
            <button type="button" :class="bulkBtn" :disabled="bulkBusy" :title="t('library.bulk_mark_unread')" :aria-label="t('library.bulk_mark_unread')" @click="runBulk('unread')">
              <Mail class="h-3.5 w-3.5" />
            </button>
          </template>
          <CategoryMenu model-value="" :options="assignOptions" @select="bulkSetCategory">
            <template #trigger>
              <button type="button" :class="bulkBtn" :disabled="bulkBusy" :title="t('library.bulk_category')" :aria-label="t('library.bulk_category')" data-testid="folder-bulk-category">
                <Tag class="h-3.5 w-3.5" /><ChevronDown class="h-3 w-3 opacity-60" />
              </button>
            </template>
          </CategoryMenu>
          <ExportMenu
            :label="t('export_selection.selected_button')"
            :trigger-class="bulkBtn"
            :disabled="bulkBusy || exporter.busy.value"
            testid="folder-export-selected"
            @pick="exportSelected"
          />
          <button
            v-if="canDelete"
            type="button"
            :class="cn(bulkBtn, 'border-transparent bg-destructive-solid text-destructive-foreground hover:bg-destructive-solid/95')"
            :disabled="bulkBusy"
            :title="t('library.bulk_delete')"
            :aria-label="t('library.bulk_delete')"
            @click="deleteConfirmOpen = true"
          >
            <Trash2 class="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            :class="cn(bulkBtn, 'border-transparent bg-transparent')"
            :title="t('library.clear_selection')"
            :aria-label="t('library.clear_selection')"
            :disabled="bulkBusy"
            @click="selected.clear()"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
        <div v-else class="flex min-w-0 flex-1 items-center gap-2">
          <div class="min-w-0">
            <h2 class="truncate text-base font-semibold" :title="title">{{ title }}</h2>
            <p class="text-xs text-muted-foreground">{{ t('folders.count', { n: total }, total) }}</p>
          </div>
          <span v-if="headerTarget" class="ml-auto shrink-0">
          <FolderMenu
            :name="headerTarget.name" :read-tracking="readTracking" :categories="assignOptions" :can-delete="canDelete"
            :delete-blocked="deleteBlocked(headerTarget)" :delete-link="accountLink(headerTarget)" :disabled="menuBusy" always-visible testid="folder-header-menu"
            :open="menuOpen('header')" @update:open="(o: boolean) => setMenuOpen('header', o)"
            v-on="menuHandlers(headerTarget)"
          />
          </span>
        </div>
      </header>
      <div ref="listEl" class="min-h-0 flex-1 overflow-y-auto" data-testid="folder-list">
        <p v-if="listError" class="p-4 text-sm text-destructive">{{ listError }}</p>
        <p v-else-if="!loading && items.length === 0" class="p-6 text-center text-sm text-muted-foreground">
          <BeforeEmailNote v-if="fq && searchesBeforeEmail(fq)" />
          <template v-else>{{ fq ? t('folders.no_match') : t('folders.empty') }}</template>
        </p>
        <div
          v-for="e in items"
          :key="e.sha256"
          :class="cn('relative flex border-b hover:bg-accent/60',
            selected.has(e.sha256) && 'forced-selected bg-accent/50',
            e.sha256 === openSha && 'bg-primary/10 hover:bg-primary/15')"
        >
          <span v-if="readTracking && !e.read" role="img" class="pointer-events-none absolute left-1 top-[1.1rem] h-1.5 w-1.5 rounded-full bg-primary" :aria-label="t('folders.unread')" />
          <!-- The checkbox has its own hit area, so selecting never opens the email -->
          <label class="flex shrink-0 cursor-pointer items-start pl-4 pr-1 pt-[0.95rem]" @mousedown="rangeSel.preventShiftTextSelect">
            <input
              type="checkbox"
              class="h-4 w-4 cursor-pointer accent-primary"
              :checked="selected.has(e.sha256)"
              :aria-label="t('folders.select_row', { subject: e.subject || t('library.no_subject') })"
              data-testid="folder-row-check"
              @click.stop="onRowCheckboxClick(e.sha256, $event)"
            />
          </label>
          <button
            type="button"
            :data-sha="e.sha256"
            :aria-current="e.sha256 === openSha ? 'true' : undefined"
            class="block min-w-0 flex-1 py-3 pl-2 pr-4 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
            @mousedown="rangeSel.preventShiftTextSelect"
            @click="onRowClick(e.sha256, $event)"
          >
          <span class="flex items-baseline gap-2 text-sm">
            <span :class="['min-w-0 flex-1 truncate', readTracking && !e.read ? 'font-semibold' : '']">{{ rowName(e) }}</span>
            <time class="shrink-0 whitespace-nowrap text-xs text-muted-foreground">{{ formatDateCompact(e.sent_at) }}</time>
          </span>
          <span class="mt-0.5 flex items-center gap-1.5 text-sm">
            <span :class="['min-w-0 flex-1 truncate', readTracking && !e.read ? 'font-semibold' : 'text-muted-foreground']">
              {{ e.subject || t('library.no_subject') }}
            </span>
            <span v-if="(e.thread_count ?? 1) > 1" class="shrink-0 rounded-full border px-1.5 text-xs tabular-nums text-muted-foreground">{{ e.thread_count }}</span>
            <Paperclip v-if="e.has_attachments" class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
            <span
              v-if="e.signature"
              role="img"
              :aria-label="t(`library.signed_${e.signature.replace('-', '_')}`)"
              :title="t(`library.signed_${e.signature.replace('-', '_')}`)"
              class="inline-flex shrink-0 text-muted-foreground"
            >
              <Signature class="h-3.5 w-3.5" />
            </span>
            <component
              :is="flagIcon(e.flag)"
              v-if="quarantined(e.flag)"
              :class="['h-3.5 w-3.5 shrink-0', e.flag === 'phishing' ? 'text-destructive' : 'text-amber-500']"
              :aria-label="t(`viewer.flag_${e.flag}`)"
              data-testid="folder-row-flag"
            />
            <Star v-if="e.starred" class="h-3.5 w-3.5 shrink-0 text-amber-500" fill="currentColor" />
            <CategoryDot v-if="e.category_id && categoryById.get(e.category_id)" :color="categoryById.get(e.category_id)!.color" :name="labelFor(categoryById.get(e.category_id))" />
          </span>
          </button>
        </div>
        <div v-if="items.length < total" class="p-3 text-center">
          <button type="button" class="text-sm text-primary hover:underline disabled:opacity-50" :disabled="loading" @click="loadList(true)">
            {{ t('folders.load_more', { n: total - items.length }) }}
          </button>
        </div>
      </div>
    </section>

    <!-- 3. Reading pane -->
    <section class="min-h-0 overflow-y-auto p-4 md:p-5" :aria-label="t('folders.reading_pane')" data-testid="reading-pane">
      <EmailDetail v-if="openSha" class="mx-auto max-w-[64rem]" :sha="openSha" embedded @open="openEmail" @deleted="onDeleted" @changed="onChanged" @saved="onSaved" />
      <div v-else class="flex h-full flex-col items-center justify-center gap-2 text-center text-sm text-muted-foreground">
        <Mail class="h-8 w-8 opacity-40" />
        <p>{{ t('folders.pick_email') }}</p>
      </div>
    </section>
  </div>
  <DeleteEmailsDialog
    v-model:open="deleteConfirmOpen"
    :title="selectionHasThreads
      ? t('library.bulk_delete_title_threads', { count: selected.size }, selected.size)
      : t('library.bulk_delete_title', { count: selected.size }, selected.size)"
    :description="t('library.bulk_delete_body')"
    :confirm-label="t('library.bulk_delete_confirm')"
    :cancel-label="t('library.bulk_delete_cancel')"
    @confirm="bulkDelete"
  />
  <PromptDialog
    v-model:open="renameOpen"
    :title="t('folders.menu.rename_title')"
    :description="renameTarget && renameTarget.original !== renameTarget.name
      ? t('folders.menu.rename_body_renamed', { original: renameTarget.original })
      : t('folders.menu.rename_body')"
    :label="t('folders.menu.rename_label')"
    :initial-value="renameTarget?.name"
    :confirm-label="t('folders.menu.rename_confirm')"
    :cancel-label="t('library.bulk_delete_cancel')"
    :busy="menuBusy"
    @submit="doRename"
  />
  <ConfirmDialog
    v-model:open="folderDeleteOpen"
    :title="t('folders.menu.delete_title', { name: deleteTarget?.name ?? '' })"
    :description="t('folders.menu.delete_body', { count: deleteTarget?.total ?? 0 }, deleteTarget?.total ?? 0)"
    :confirm-label="t('folders.menu.delete_confirm', { count: deleteTarget?.total ?? 0 }, deleteTarget?.total ?? 0)"
    :cancel-label="t('library.bulk_delete_cancel')"
    destructive
    @confirm="doDelete"
  />
  </div>
</template>
