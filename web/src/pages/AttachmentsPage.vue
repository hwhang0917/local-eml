<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { useDebounceFn } from '@vueuse/core'
import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'
import {
  ChevronDown,
  ChevronRight,
  Download,
  ExternalLink,
  Lock,
  Mail,
  RotateCcw,
  X,
} from '@lucide/vue'
import {
  api,
  ATTACHMENT_KINDS,
  type AttachmentItem,
  type AttachmentKind,
  type AttachmentListParams,
  type ZipFile,
} from '@/lib/api'
import { KIND_ICONS } from '@/lib/attachmentKinds'
import { canOpenEntry, splitPath } from '@/lib/zipPreview'
import { zipEntryPreviewKind } from '@/lib/attachmentPreview'
import { clauseValue, dayValue, fileNameTerms, senderTerms, setClause, setDateClauses } from '@/lib/searchQuery'
import SearchHelp from '@/components/SearchHelp.vue'
import Highlight from '@/components/ui/Highlight.vue'
import {
  attachmentName,
  dateFormat,
  formatBytes,
  formatDate,
  formatDateAbsolute,
  formatDateCompact,
  isoFromSeconds,
  senderName,
} from '@/lib/format'
import { useAttachmentOpener } from '@/composables/useAttachmentOpener'
import { onMailSignal } from '@/composables/useMailEvents'
import { atLeastLg, atLeastMd, atLeastSm, atLeastXl } from '@/composables/useWidth'
import { PAGE_SIZES, TYPING_DEBOUNCE_MS, useListQuery } from '@/composables/useListQuery'
import Input from '@/components/ui/Input.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import AttachmentPreviewDialog from '@/components/AttachmentPreviewDialog.vue'
import ContactLink from '@/components/ContactLink.vue'
import DateRangePicker from '@/components/ui/DateRangePicker.vue'
import PageNav from '@/components/ui/PageNav.vue'
import SortHeader from '@/components/ui/SortHeader.vue'
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from '@/components/ui/select'

const ALL_KINDS = 'all'

type SortCol = NonNullable<AttachmentListParams['sort']>
type Order = NonNullable<AttachmentListParams['order']>

const { t, locale } = useI18n()
const n = (v: number) => v.toLocaleString(locale.value)

const items = ref<AttachmentItem[]>([])
const total = ref(0)
const totalBytes = ref(0)
const kindCounts = ref<Partial<Record<AttachmentKind, number>>>({})
const loading = ref(false)
const loadError = ref('')
const {
  param, pushQuery, offset, limit, goPrevPage, goNextPage, setPageSize, pageLabel, typedFilter, sortBy,
} = useListQuery('attachments-page-size')

const q = computed(() => param('q'))
// As in the Library, the controls beside the search box are views of the
// query: the sender is "from:park" in the box, the file type "type:pdf".
const isKind = (k: string): k is AttachmentKind => (ATTACHMENT_KINDS as readonly string[]).includes(k)
const kinds = computed(() => clauseValue(q.value, 'type').toLowerCase().split(',').map((k) => k.trim()).filter(isKind))
const kindLabel = computed(() =>
  kinds.value.length ? kinds.value.map((k) => t(`attachments.kind.${k}`)).join(', ') : t('attachments.kind_all'))
// Typing type:pdf,image picks two, which no single item in the menu stands for.
const kindChoice = computed(() => (kinds.value.length > 1 ? '' : kinds.value[0] ?? ALL_KINDS))
const from = computed(() => dayValue(q.value, 'after'))
const to = computed(() => dayValue(q.value, 'until'))
const nameHighlight = computed(() => fileNameTerms(q.value))
const senderHighlight = computed(() => senderTerms(q.value))
const sort = computed<SortCol>(() => param('sort', 'date') as SortCol)
const order = computed<Order>(() => param('order', 'desc') as Order)

const searchInput = typedFilter('q')
const searchEl = ref<InstanceType<typeof Input> | null>(null)

function setQuery(next: string) {
  searchInput.value = next
  pushQuery({ q: next || undefined, offset: undefined })
}

// The sender box edits the from: clause of what the search box says now,
// which may be ahead of the URL while someone is typing.
const senderInput = ref(clauseValue(q.value, 'from'))
const pushSender = useDebounceFn(() => {
  const v = senderInput.value.trim()
  if (v !== clauseValue(searchInput.value, 'from')) setQuery(setClause(searchInput.value, 'from', v))
}, TYPING_DEBOUNCE_MS)
watch(senderInput, () => pushSender())
watch(q, () => {
  const v = clauseValue(q.value, 'from')
  if (v !== senderInput.value.trim()) senderInput.value = v
})

function insertOperator(text: string) {
  const cur = searchInput.value.trimEnd()
  searchInput.value = (cur ? cur + ' ' : '') + text + (text.endsWith(':') ? '' : ' ')
  requestAnimationFrame(() => {
    const root = (searchEl.value as { $el?: HTMLElement } | null)?.$el
    const el = root instanceof HTMLInputElement ? root : root?.querySelector('input')
    el?.focus()
    el?.setSelectionRange(el.value.length, el.value.length)
  })
}

const params = computed<AttachmentListParams>(() => ({
  q: q.value || undefined,
  sort: sort.value,
  order: order.value,
  limit: limit.value,
  offset: offset.value,
}))

let latest = 0
async function load(quiet = false) {
  const ticket = ++latest
  if (!quiet) loading.value = true
  try {
    const r = await api.listAttachments(params.value)
    if (ticket !== latest) return // a newer query is already on its way
    items.value = r.items
    total.value = r.total
    totalBytes.value = r.total_bytes
    kindCounts.value = r.kinds
    loadError.value = ''
  } catch (e) {
    if (ticket !== latest) return
    loadError.value = String(e)
    // With no rows the table itself says so; a toast would only repeat it.
    if (!quiet && items.value.length) toast.error(t('attachments.load_error'), { description: String(e) })
  } finally {
    if (ticket === latest) loading.value = false
  }
}
watch(params, () => load(), { deep: true })

// Links and bookmarks from before the controls wrote into the query carry
// sender=, kind=, from= and to=. Fold them into q once.
const LEGACY_PARAMS = ['sender', 'kind', 'from', 'to'] as const
const route = useRoute()
const router = useRouter()
onMounted(async () => {
  if (LEGACY_PARAMS.some((k) => param(k) !== '')) {
    let next = q.value
    if (param('sender')) next = setClause(next, 'from', param('sender'))
    if (isKind(param('kind'))) next = setClause(next, 'type', param('kind'))
    if (param('from') || param('to')) next = setDateClauses(next, { from: param('from'), to: param('to') })
    const query: LocationQueryRaw = { ...route.query, q: next || undefined }
    for (const k of LEGACY_PARAMS) delete query[k]
    await router.replace({ query })
    // A change to q loads through the watch above; anything else doesn't.
    if (latest > 0) return
  }
  void load()
})

// New mail may bring new attachments; refresh in place without a spinner.
const refreshSoon = useDebounceFn(() => load(true), 400)
const stopMailSignal = onMailSignal(() => void refreshSoon())
onUnmounted(stopMailSignal)

// Names read naturally A→Z; everything else starts biggest/newest first.
const ALPHABETICAL_COLUMNS: readonly SortCol[] = ['name', 'type', 'sender']
function setSort(col: SortCol) {
  sortBy(col, ALPHABETICAL_COLUMNS.includes(col) ? 'asc' : 'desc', { sort: sort.value, order: order.value })
}
function setKind(v: unknown) {
  const k = String(v ?? '')
  setQuery(setClause(searchInput.value, 'type', k === ALL_KINDS ? '' : k))
}

function setDateRange(range: { from: string; to: string }) {
  setQuery(setDateClauses(searchInput.value, range))
}

const hasActiveFilters = computed(() => q.value !== '')
function resetFilters() {
  senderInput.value = ''
  setQuery('')
}

const pageInfo = computed(() => pageLabel(items.value.length, total.value))
const kindTotal = computed(() => ATTACHMENT_KINDS.reduce((sum, k) => sum + (kindCounts.value[k] ?? 0), 0))

// Mirrors the server's inlineSafe: only these open in a browser tab. The
// server enforces it anyway; this decides whether to offer "Open" at all.
function canOpen(a: AttachmentItem) {
  const ct = a.content_type
  if (ct.startsWith('image/')) return !ct.includes('svg')
  return ct.startsWith('audio/') || ct.startsWith('video/') || ct === 'application/pdf' || ct === 'text/plain'
}

function openURL(a: AttachmentItem) {
  return api.attachmentURL(a.email_sha256, a.index, true)
}
function downloadURL(a: AttachmentItem) {
  return api.attachmentURL(a.email_sha256, a.index)
}
function emailRoute(a: AttachmentItem) {
  return { name: 'viewer', params: { sha: a.email_sha256 }, query: { tab: 'attachments', att: String(a.index) } }
}

// Clicking a file name always stays on this page: a file we can render opens
// in the preview modal, anything else asks before downloading. The row's
// icons keep their direct jobs (open in a tab, download, go to the email).
const {
  previewing, previewOpen, previewEntry, confirming, confirmOpen, open: openAttachment, download,
} = useAttachmentOpener()

// --- zips open like threads: a count badge expands the files inside ---

// Rows past this point link to the email, whose preview lists everything.
const ZIP_ROWS_MAX = 50

type ZipRows = { status: 'loading' | 'ready' | 'unreadable'; files: ZipFile[]; total: number }
const expandedZips = ref(new Map<string, ZipRows>())

function rowKey(a: AttachmentItem) {
  return `${a.email_sha256}/${a.index}`
}

async function toggleZip(a: AttachmentItem) {
  const key = rowKey(a)
  if (expandedZips.value.has(key)) {
    expandedZips.value.delete(key)
    return
  }
  expandedZips.value.set(key, { status: 'loading', files: [], total: 0 })
  try {
    const l = await api.getZipEntries(a.email_sha256, a.index)
    if (!expandedZips.value.has(key)) return // collapsed meanwhile
    const files = l.entries.filter((e) => !e.dir)
    expandedZips.value.set(key, { status: 'ready', files: files.slice(0, ZIP_ROWS_MAX), total: l.files })
  } catch {
    if (expandedZips.value.has(key)) expandedZips.value.set(key, { status: 'unreadable', files: [], total: 0 })
  }
}

// What shows under a zip row: everything once expanded, otherwise just the
// files the search matched, so a hit inside a zip is visible at a glance.
function zipRows(a: AttachmentItem): ZipFile[] {
  const open = expandedZips.value.get(rowKey(a))
  if (open) return open.files
  return q.value ? (a.entry_matches ?? []) : []
}
function moreZipMatches(a: AttachmentItem) {
  if (expandedZips.value.has(rowKey(a)) || !q.value) return 0
  return (a.entry_match_count ?? 0) - (a.entry_matches?.length ?? 0)
}
function moreZipFiles(a: AttachmentItem) {
  const open = expandedZips.value.get(rowKey(a))
  return open?.status === 'ready' ? open.total - open.files.length : 0
}
function canPreviewEntry(f: ZipFile) {
  return canOpenEntry(f) && zipEntryPreviewKind(f) !== null
}
// A new page or search starts with every zip collapsed.
watch(items, () => expandedZips.value.clear())

// Below sm the date and sender move under the file name (see the template).
const stacked = computed(() => !atLeastSm.value)
const colCount = computed(() => (stacked.value ? 2 : 4) + Number(atLeastMd.value) + Number(atLeastLg.value) + Number(atLeastXl.value))
</script>

<template>
  <section class="flex-1 min-w-0">
    <div class="mb-4 flex flex-wrap items-center gap-3">
      <h1 class="text-2xl font-semibold tracking-tight">{{ t('attachments.title') }}</h1>
      <p v-if="total > 0" class="text-sm text-muted-foreground tabular-nums">
        {{ t('attachments.summary', { count: n(total), size: formatBytes(totalBytes) }, total) }}
      </p>
      <div class="ml-auto flex flex-wrap items-center justify-end gap-3">
        <label class="flex items-center gap-2 text-sm text-muted-foreground" :title="t('library.per_page')">
          <span class="hidden sm:inline">{{ t('library.per_page') }}</span>
          <Select :model-value="String(limit)" @update:model-value="setPageSize">
            <SelectTrigger class="w-24 h-8">
              <SelectValue>{{ limit }}</SelectValue>
            </SelectTrigger>
            <SelectContent>
              <SelectItem v-for="size in PAGE_SIZES" :key="size" :value="String(size)">{{ size }}</SelectItem>
            </SelectContent>
          </Select>
        </label>
        <PageNav
          :info="pageInfo"
          :can-prev="offset > 0"
          :can-next="offset + limit < total"
          @prev="goPrevPage"
          @next="goNextPage"
        />
      </div>
    </div>

    <div class="flex items-center flex-wrap gap-3 mb-4">
      <div class="relative min-w-[14rem] max-w-md flex-1">
        <Input
          ref="searchEl"
          v-model="searchInput"
          type="search"
          :placeholder="t('attachments.search_placeholder')"
          :aria-label="t('attachments.search_placeholder')"
          class="w-full pr-16 [&::-webkit-search-cancel-button]:appearance-none"
        />
        <div class="absolute right-2 top-1/2 flex -translate-y-1/2 items-center gap-0.5">
          <button
            v-if="searchInput"
            type="button"
            :aria-label="t('library.clear_search')"
            :title="t('library.clear_search')"
            class="inline-flex h-6 w-6 items-center justify-center rounded-sm
              text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            @click="searchInput = ''"
          >
            <X class="h-4 w-4" />
          </button>
          <SearchHelp files @insert="insertOperator" />
        </div>
      </div>
      <div class="w-full max-w-48">
        <Input
          v-model="senderInput"
          type="search"
          :placeholder="t('attachments.sender_placeholder')"
          :aria-label="t('attachments.sender_placeholder')"
          class="w-full [&::-webkit-search-cancel-button]:appearance-none"
        />
      </div>
      <Select :model-value="kindChoice" @update:model-value="setKind">
        <SelectTrigger class="h-8 w-52" :aria-label="t('attachments.kind_label')">
          <SelectValue><span class="truncate">{{ kindLabel }}</span></SelectValue>
        </SelectTrigger>
        <SelectContent>
          <SelectItem :value="ALL_KINDS">
            <span class="flex items-center gap-2">
              <span>{{ t('attachments.kind_all') }}</span>
              <span class="tabular-nums text-muted-foreground">{{ n(kindTotal) }}</span>
            </span>
          </SelectItem>
          <SelectItem v-for="k in ATTACHMENT_KINDS" :key="k" :value="k">
            <span class="flex items-center gap-2">
              <span class="flex items-center gap-2">
                <component :is="KIND_ICONS[k]" class="h-4 w-4 text-muted-foreground" />
                {{ t(`attachments.kind.${k}`) }}
              </span>
              <span class="tabular-nums text-muted-foreground">{{ n(kindCounts[k] ?? 0) }}</span>
            </span>
          </SelectItem>
        </SelectContent>
      </Select>
      <DateRangePicker :from="from" :to="to" @change="setDateRange" />
      <Button variant="outline" size="sm" :title="t('library.reset')" :disabled="!hasActiveFilters" @click="resetFilters">
        <RotateCcw class="h-4 w-4" />
        <span class="ml-1.5">{{ t('library.reset') }}</span>
      </Button>
    </div>

    <Card class="overflow-hidden" :aria-busy="loading">
      <table class="w-full text-sm table-fixed">
        <caption class="sr-only">{{ t('attachments.table_caption') }}</caption>
        <!-- A narrower window drops columns rather than squeezing the file
             name to nothing: the email's subject first (the envelope button
             still jumps to it), then the type (the icon shows it), then the
             size. The name takes whatever width is left. -->
        <colgroup>
          <col :class="atLeastXl ? 'w-[30%]' : ''" />
          <col v-if="atLeastLg" class="w-36" />
          <col v-if="atLeastMd" class="w-24" />
          <template v-if="!stacked">
            <col class="w-52" />
            <col class="w-36" />
          </template>
          <col v-if="atLeastXl" />
          <col class="w-28" />
        </colgroup>
        <thead class="bg-muted/40 text-xs uppercase text-muted-foreground">
          <tr class="h-10">
            <SortHeader :label="t('attachments.col.name')" col="name" :sort="sort" :order="order" @sort="setSort" />
            <SortHeader v-if="atLeastLg" :label="t('attachments.col.type')" col="type" :sort="sort" :order="order" @sort="setSort" />
            <SortHeader v-if="atLeastMd" :label="t('attachments.col.size')" col="size" :sort="sort" :order="order" align="right" @sort="setSort" />
            <template v-if="!stacked">
              <SortHeader :label="t('attachments.col.date')" col="date" :sort="sort" :order="order" @sort="setSort" />
              <SortHeader :label="t('attachments.col.sender')" col="sender" :sort="sort" :order="order" @sort="setSort" />
            </template>
            <th v-if="atLeastXl" scope="col" class="px-3 py-2 text-left">{{ t('attachments.col.email') }}</th>
            <th scope="col" class="px-3 py-2"><span class="sr-only">{{ t('attachments.col.actions') }}</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading && items.length === 0">
            <td :colspan="colCount" class="px-3 py-6 text-center text-muted-foreground">{{ t('library.loading') }}</td>
          </tr>
          <tr v-else-if="items.length === 0 && loadError">
            <td :colspan="colCount" class="px-3 py-6 text-center" role="alert">
              <p class="text-destructive">{{ t('attachments.load_error') }}</p>
              <p class="mt-1 text-xs text-muted-foreground font-mono break-all">{{ loadError }}</p>
              <Button variant="outline" size="sm" class="mt-3" @click="load()">{{ t('viewer.load_error_retry') }}</Button>
            </td>
          </tr>
          <tr v-else-if="items.length === 0">
            <td :colspan="colCount" class="px-3 py-6 text-center text-muted-foreground">
              <template v-if="hasActiveFilters">{{ t('attachments.no_matches') }}</template>
              <template v-else>{{ t('attachments.empty') }}</template>
            </td>
          </tr>
          <template v-for="a in items" :key="rowKey(a)">
          <tr class="border-t hover:bg-accent/50">
            <td class="px-3 py-2">
              <span class="flex min-w-0 items-center gap-2">
                <component :is="KIND_ICONS[a.kind]" class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                <button
                  v-if="a.entry_count"
                  type="button"
                  :aria-expanded="expandedZips.has(rowKey(a))"
                  :aria-label="t('attachments.expand_zip', { count: a.entry_count }, a.entry_count)"
                  :title="t('attachments.inside_count', { count: n(a.entry_count) }, a.entry_count)"
                  class="inline-flex shrink-0 items-center gap-0.5 rounded-sm border border-hairline bg-pearl px-1 py-0.5
                    text-xs tabular-nums text-muted-foreground hover:text-foreground
                    focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  @click="toggleZip(a)"
                >
                  <component :is="expandedZips.has(rowKey(a)) ? ChevronDown : ChevronRight" class="h-3 w-3" />
                  {{ n(a.entry_count) }}
                </button>
                <button
                  type="button"
                  :title="attachmentName(a)"
                  aria-haspopup="dialog"
                  class="min-w-0 truncate rounded-xs text-left font-medium hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  @click="openAttachment(a)"
                ><Highlight :text="attachmentName(a)" :query="nameHighlight" /></button>
              </span>
              <!-- Below sm: the date and sender columns, on a small line. -->
              <span v-if="stacked" class="mt-0.5 flex min-w-0 items-center gap-1.5 pl-6 text-xs text-muted-foreground">
                <time
                  class="shrink-0"
                  :datetime="isoFromSeconds(a.sent_at) || undefined"
                  :title="formatDateAbsolute(isoFromSeconds(a.sent_at))"
                >{{ formatDateCompact(isoFromSeconds(a.sent_at)) }}</time>
                <span aria-hidden="true">·</span>
                <span class="min-w-0 truncate" :title="a.email_from"><ContactLink :header="a.email_from"><Highlight :text="senderName(a.email_from)" :query="senderHighlight" /></ContactLink></span>
              </span>
            </td>
            <td v-if="atLeastLg" class="px-3 py-2 truncate text-muted-foreground" :title="a.content_type">
              {{ t(`attachments.kind.${a.kind}`) }}
            </td>
            <td v-if="atLeastMd" class="px-3 py-2 text-right whitespace-nowrap tabular-nums text-muted-foreground">{{ formatBytes(a.size) }}</td>
            <template v-if="!stacked">
              <td class="px-3 py-2 whitespace-nowrap text-muted-foreground">
                <time
                  :datetime="isoFromSeconds(a.sent_at) || undefined"
                  :title="dateFormat === 'relative' ? formatDateAbsolute(isoFromSeconds(a.sent_at)) : undefined"
                >{{ formatDate(isoFromSeconds(a.sent_at)) }}</time>
              </td>
              <td class="px-3 py-2 truncate" :title="a.email_from"><ContactLink :header="a.email_from"><Highlight :text="senderName(a.email_from)" :query="senderHighlight" /></ContactLink></td>
            </template>
            <td v-if="atLeastXl" class="px-3 py-2 truncate">
              <RouterLink
                :to="emailRoute(a)"
                :title="a.email_subject || t('library.no_subject')"
                class="inline-block max-w-full truncate align-middle leading-6 rounded-xs text-muted-foreground hover:text-foreground hover:underline
                  focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >{{ a.email_subject || t('library.no_subject') }}</RouterLink>
            </td>
            <td class="px-3 py-2">
              <div class="flex items-center justify-end gap-1">
                <a
                  v-if="canOpen(a)"
                  :href="openURL(a)"
                  target="_blank"
                  rel="noopener"
                  :title="t('attachments.open')"
                  :aria-label="t('attachments.open_named', { name: attachmentName(a) })"
                  class="inline-flex h-7 w-7 items-center justify-center rounded-sm text-muted-foreground
                    hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <ExternalLink class="h-4 w-4" />
                </a>
                <span v-else class="h-7 w-7" aria-hidden="true"></span>
                <a
                  :href="downloadURL(a)"
                  :title="t('viewer.download')"
                  :aria-label="t('attachments.download_named', { name: attachmentName(a) })"
                  class="inline-flex h-7 w-7 items-center justify-center rounded-sm text-muted-foreground
                    hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <Download class="h-4 w-4" />
                </a>
                <RouterLink
                  :to="emailRoute(a)"
                  :title="t('attachments.go_to_email')"
                  :aria-label="t('attachments.go_to_email')"
                  class="inline-flex h-7 w-7 items-center justify-center rounded-sm text-muted-foreground
                    hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <Mail class="h-4 w-4" />
                </RouterLink>
              </div>
            </td>
          </tr>
          <!-- The zip's files, indented under it like messages under a thread. -->
          <tr v-if="expandedZips.get(rowKey(a))?.status === 'loading'" class="bg-muted/20">
            <td :colspan="colCount" class="py-1.5 pl-12 pr-3 text-muted-foreground" role="status">{{ t('attachments.zip_loading') }}</td>
          </tr>
          <tr v-else-if="expandedZips.get(rowKey(a))?.status === 'unreadable'" class="bg-muted/20">
            <td :colspan="colCount" class="py-1.5 pl-12 pr-3 text-muted-foreground">{{ t('attachments.zip_unreadable') }}</td>
          </tr>
          <tr
            v-for="f in zipRows(a)"
            :key="`${rowKey(a)}:${f.pos}`"
            class="border-t bg-muted/20"
          >
            <td class="py-1.5 pl-12 pr-3">
              <span class="flex min-w-0 items-center gap-1.5" :title="f.name">
                <Lock
                  v-if="f.encrypted"
                  class="h-3.5 w-3.5 shrink-0 text-amber-600 dark:text-amber-400"
                  role="img"
                  :aria-label="t('viewer.zip_preview.locked_file')"
                />
                <component
                  :is="canPreviewEntry(f) ? 'button' : 'span'"
                  v-bind="canPreviewEntry(f) ? { type: 'button', 'aria-haspopup': 'dialog', onClick: () => openAttachment(a, f.pos) } : {}"
                  class="truncate rounded-xs text-left"
                  :class="canPreviewEntry(f) && 'hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'"
                >
                  <span class="text-muted-foreground"><Highlight :text="splitPath(f.name).dir" :query="nameHighlight" /></span>
                  <Highlight :text="splitPath(f.name).base" :query="nameHighlight" />
                </component>
              </span>
            </td>
            <td v-if="atLeastLg" class="px-3 py-1.5"></td>
            <td v-if="atLeastMd" class="px-3 py-1.5 text-right whitespace-nowrap tabular-nums text-muted-foreground">{{ formatBytes(f.size) }}</td>
            <td :colspan="colCount - 1 - Number(atLeastLg) - Number(atLeastMd)" class="px-3 py-1.5">
              <a
                v-if="canOpenEntry(f)"
                :href="api.zipEntryURL(a.email_sha256, a.index, f.pos)"
                :title="t('viewer.download')"
                :aria-label="t('attachments.download_named', { name: splitPath(f.name).base })"
                class="ml-auto mr-8 flex h-6 w-7 items-center justify-center rounded-sm text-muted-foreground
                  hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Download class="h-4 w-4" />
              </a>
            </td>
          </tr>
          <tr v-if="moreZipMatches(a) > 0" class="bg-muted/20">
            <td :colspan="colCount" class="py-1.5 pl-12 pr-3">
              <button type="button" class="text-xs text-muted-foreground underline hover:text-foreground" @click="toggleZip(a)">
                {{ t('attachments.more_matches', { count: n(moreZipMatches(a)) }, moreZipMatches(a)) }}
              </button>
            </td>
          </tr>
          <tr v-if="moreZipFiles(a) > 0" class="bg-muted/20">
            <td :colspan="colCount" class="py-1.5 pl-12 pr-3">
              <RouterLink :to="emailRoute(a)" class="text-xs text-muted-foreground underline hover:text-foreground">
                {{ t('attachments.zip_more', { count: n(moreZipFiles(a)) }, moreZipFiles(a)) }}
              </RouterLink>
            </td>
          </tr>
          </template>
        </tbody>
      </table>
    </Card>

    <div v-if="items.length" class="mt-4 flex justify-end">
      <PageNav
        bottom
        :info="pageInfo"
        :can-prev="offset > 0"
        :can-next="offset + limit < total"
        @prev="goPrevPage"
        @next="goNextPage"
      />
    </div>

    <AttachmentPreviewDialog
      v-model:open="previewOpen"
      :attachment="previewing"
      :name="previewing ? attachmentName(previewing) : ''"
      :open-entry="previewEntry"
    />
    <ConfirmDialog
      v-model:open="confirmOpen"
      :title="t('attachments.download_confirm.title')"
      :description="confirming ? t('attachments.download_confirm.body', { name: attachmentName(confirming), size: formatBytes(confirming.size) }) : ''"
      :confirm-label="t('viewer.download')"
      :cancel-label="t('attachments.download_confirm.cancel')"
      @confirm="confirming && download(confirming)"
    />
  </section>
</template>
