<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { useDebounceFn, useStorage } from '@vueuse/core'
import {
  ArrowLeft,
  ChevronDown,
  File,
  FileArchive,
  FileImage,
  FilePlay,
  FileSpreadsheet,
  FileText,
  FileType,
  Library,
  Paperclip,
  Search,
  Star,
  Tag,
  UserRound,
  X,
} from '@lucide/vue'
import {
  ApiError,
  api,
  withClause,
  type AttachmentItem,
  type AttachmentKind,
  type ContactDetail,
  type Email,
} from '@/lib/api'
import { contactRoute } from '@/lib/contacts'
import { pageTitle } from '@/lib/app'
import { previewKind } from '@/lib/attachmentPreview'
import { startDownload } from '@/lib/download'
import { formatBytes, formatDate, formatDateAbsolute, senderName } from '@/lib/format'
import { NO_CATEGORY, parseCategoryValue, useCategories } from '@/composables/useCategories'
import { useSelectionExport, type ExportFormat } from '@/composables/useSelectionExport'
import { onMailSignal } from '@/composables/useMailEvents'
import { useReadTracking } from '@/composables/useReadTracking'
import Card from '@/components/ui/Card.vue'
import Input from '@/components/ui/Input.vue'
import Button from '@/components/ui/Button.vue'
import CategoryMenu from '@/components/ui/CategoryMenu.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import ExportMenu from '@/components/ExportMenu.vue'
import ContactAvatar from '@/components/ContactAvatar.vue'
import AttachmentPreviewDialog from '@/components/AttachmentPreviewDialog.vue'
import VolumeChart from '@/components/charts/VolumeChart.vue'

// One person's page: who they are, when you wrote, the conversations, the
// files they sent, and shortcuts that act on everything with them at once.

const THREAD_PAGE = 20
const FILE_PAGE = 12
const TYPING_DEBOUNCE_MS = 250

const route = useRoute()
const router = useRouter()
const { t, locale } = useI18n()
const n = (v: number) => v.toLocaleString(locale.value)
const { options: categoryOptions, load: loadCategories } = useCategories()
const { enabled: readTracking } = useReadTracking()

const address = computed(() => {
  const a = route.query.address
  return typeof a === 'string' ? a.trim().toLowerCase() : ''
})

const contact = ref<ContactDetail | null>(null)
const notFound = ref(false)
const loadError = ref('')

async function loadContact() {
  const addr = address.value
  if (!addr) {
    notFound.value = true
    return
  }
  try {
    const c = await api.getContact(addr)
    if (addr !== address.value) return
    contact.value = c
    notFound.value = false
    loadError.value = ''
  } catch (e) {
    if (addr !== address.value) return
    if (e instanceof ApiError && (e.status === 404 || e.status === 400)) notFound.value = true
    else loadError.value = String(e)
  }
}

const title = computed(() => contact.value?.name || contact.value?.address || address.value)
watch(title, (v) => {
  document.title = pageTitle(v || t('contacts.title'))
}, { immediate: true })

// --- conversations ----------------------------------------------------------

const searchInput = ref('')
const search = ref('')
const pushSearch = useDebounceFn((v: string) => { search.value = v.trim() }, TYPING_DEBOUNCE_MS)
watch(searchInput, (v) => pushSearch(v))

const threadQuery = computed(() => [withClause(address.value), search.value].filter(Boolean).join(' '))
const threads = ref<Email[]>([])
const threadTotal = ref(0)
const threadsLoading = ref(false)
let threadTicket = 0
async function loadThreads(append = false) {
  const ticket = ++threadTicket
  threadsLoading.value = true
  try {
    const r = await api.listEmails({
      q: threadQuery.value,
      group: 'thread',
      sort: 'sent_at',
      order: 'desc',
      limit: THREAD_PAGE,
      offset: append ? threads.value.length : 0,
    })
    if (ticket !== threadTicket) return
    threads.value = append ? [...threads.value, ...r.items] : r.items
    threadTotal.value = r.total
  } catch (e) {
    toast.error(t('contacts.load_error'), { description: String(e) })
  } finally {
    if (ticket === threadTicket) threadsLoading.value = false
  }
}
watch(threadQuery, () => loadThreads())

// --- files they sent --------------------------------------------------------

const files = ref<AttachmentItem[]>([])
const fileTotal = ref(0)
async function loadFiles() {
  const addr = address.value
  try {
    const r = await api.listAttachments({ sender_addr: addr, sort: 'date', order: 'desc', limit: FILE_PAGE })
    if (addr !== address.value) return
    files.value = r.items
    fileTotal.value = r.total
  } catch {
    files.value = []
    fileTotal.value = 0
  }
}

const KIND_ICONS: Record<AttachmentKind, unknown> = {
  image: FileImage,
  pdf: FileType,
  document: FileText,
  spreadsheet: FileSpreadsheet,
  archive: FileArchive,
  media: FilePlay,
  other: File,
}
const fileName = (a: AttachmentItem) => a.filename || t('viewer.attachment_fallback', { index: a.index })
const isoDate = (secs: number) => (secs > 0 ? new Date(secs * 1000).toISOString() : '')

const previewing = ref<AttachmentItem | null>(null)
const previewOpen = ref(false)
const confirming = ref<AttachmentItem | null>(null)
const confirmOpen = ref(false)
function openFile(a: AttachmentItem) {
  if (previewKind(a)) {
    previewing.value = a
    previewOpen.value = true
  } else {
    confirming.value = a
    confirmOpen.value = true
  }
}
function download(a: AttachmentItem) {
  startDownload(api.attachmentURL(a.email_sha256, a.index), a.filename).catch((err) =>
    toast.error(t('download.failed'), { description: String(err) }))
}

// --- page lifecycle ---------------------------------------------------------

function loadAll() {
  contact.value = null
  notFound.value = false
  loadError.value = ''
  threads.value = []
  files.value = []
  searchInput.value = ''
  search.value = ''
  void loadContact()
  void loadThreads()
  void loadFiles()
}
watch(address, loadAll, { immediate: true })
void loadCategories()

const refreshSoon = useDebounceFn(() => {
  void loadContact()
  void loadThreads()
  void loadFiles()
}, 400)
const stopMailSignal = onMailSignal(() => void refreshSoon())
onUnmounted(stopMailSignal)

// --- shortcuts --------------------------------------------------------------

async function toggleStar() {
  const c = contact.value
  if (!c) return
  const next = !c.starred
  c.starred = next
  try {
    await api.setContactStarred(c.address, next)
  } catch (e) {
    c.starred = !next
    toast.error(t('contacts.star_failed'), { description: String(e) })
  }
}

// Picking a category asks first: it re-files every message with this person.
const pendingCategory = ref<string | null>(null)
const categoryConfirmOpen = ref(false)
const pendingCategoryLabel = computed(() =>
  categoryOptions.value.find((o) => o.value === pendingCategory.value)?.label ?? '')
function pickCategory(v: string) {
  pendingCategory.value = v
  categoryConfirmOpen.value = true
}
async function applyCategory() {
  const c = contact.value
  if (!c || pendingCategory.value === null) return
  try {
    const r = await api.setContactCategory(c.address, parseCategoryValue(pendingCategory.value))
    toast.success(pendingCategory.value === NO_CATEGORY
      ? t('contacts.category_cleared', { count: n(r.affected) }, r.affected)
      : t('contacts.category_done', { count: n(r.affected), category: pendingCategoryLabel.value }, r.affected))
    void loadThreads()
  } catch (e) {
    toast.error(t('contacts.category_failed'), { description: String(e) })
  }
}

const exporter = useSelectionExport()
function exportAll(format: ExportFormat) {
  if (!contact.value) return
  void exporter.run(format, { kind: 'search', q: withClause(contact.value.address), total: contact.value.count })
}

// "This is me" hides the address from the contact list. The first change
// turns the server's guess into the user's own list.
async function toggleMe() {
  const c = contact.value
  if (!c) return
  try {
    const mine = (await api.getMyAddresses()).addresses
    const next = c.is_me ? mine.filter((a) => a !== c.address) : [...mine, c.address]
    await api.setMyAddresses(next)
    c.is_me = !c.is_me
    toast.success(c.is_me ? t('contacts.me_set') : t('contacts.me_unset'))
  } catch (e) {
    toast.error(t('contacts.me_failed'), { description: String(e) })
  }
}

const libraryRoute = computed(() => ({ name: 'library', query: { q: withClause(address.value) } }))
const domainRoute = computed(() =>
  contact.value?.domain ? { name: 'library', query: { q: withClause('@' + contact.value.domain) } } : undefined)

const tiles = computed(() => {
  const c = contact.value
  if (!c) return []
  return [
    { key: 'count', label: t('contacts.tile.count'), value: n(c.count) },
    { key: 'from', label: t('contacts.tile.from'), value: n(c.from_count) },
    { key: 'to', label: t('contacts.tile.to'), value: n(c.to_count) },
    { key: 'first', label: t('contacts.tile.first'), value: formatDay(c.first_at), title: formatDateAbsolute(c.first_at) },
    { key: 'last', label: t('contacts.tile.last'), value: formatDay(c.last_at), title: formatDateAbsolute(c.last_at) },
  ]
})
function formatDay(iso: string) {
  const d = new Date(iso)
  if (isNaN(d.getTime()) || d.getFullYear() < 2) return '–'
  return d.toLocaleDateString(locale.value, { year: 'numeric', month: 'short', day: 'numeric' })
}

const volumeMode = useStorage<'month' | 'year'>('contact-volume-mode', 'month')
const otherNames = computed(() => (contact.value?.names ?? []).filter((x) => x.name !== contact.value?.name))

// Who the message was with, from this person's side: their own messages show
// who they wrote to; messages to them show who wrote.
function counterpart(e: Email): string {
  if (e.from && !e.from.toLowerCase().includes(address.value)) return e.from
  return e.to[0] ?? e.from
}
function sentByThem(e: Email) {
  return e.from.toLowerCase().includes(address.value)
}

function back() {
  if (window.history.state?.back) router.back()
  else void router.push({ name: 'contacts' })
}
</script>

<template>
  <section class="flex-1 min-w-0 space-y-6">
    <button
      type="button"
      class="inline-flex items-center gap-1.5 rounded-sm text-sm text-muted-foreground hover:text-foreground
        focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      @click="back"
    >
      <ArrowLeft class="h-4 w-4" />
      {{ t('contacts.back') }}
    </button>

    <Card v-if="notFound" class="p-8 text-center">
      <UserRound class="mx-auto h-8 w-8 text-muted-foreground" />
      <h1 class="mt-3 text-lg font-semibold">{{ t('contacts.not_found_title') }}</h1>
      <p class="mt-1 text-sm text-muted-foreground">{{ t('contacts.not_found_body', { address }) }}</p>
      <RouterLink :to="{ name: 'contacts' }" class="mt-4 inline-block text-sm underline">{{ t('contacts.all') }}</RouterLink>
    </Card>
    <Card v-else-if="loadError" class="p-4 sm:p-6 text-sm text-destructive">{{ loadError }}</Card>
    <template v-else-if="contact">
      <!-- Who they are -->
      <Card class="p-5">
        <div class="flex flex-wrap items-start gap-4">
          <ContactAvatar :name="contact.name" :address="contact.address" size="lg" />
          <!-- basis-64: the actions move to their own row before they squeeze
               the name and address down to a few letters per line. -->
          <div class="min-w-0 flex-1 basis-64">
            <h1 class="flex items-center gap-2 text-2xl font-semibold tracking-tight">
              <span class="truncate" data-testid="contact-name">{{ contact.name || contact.address }}</span>
              <span
                v-if="contact.is_me"
                class="shrink-0 rounded-full border border-hairline px-2 py-0.5 text-xs font-normal text-muted-foreground"
              >{{ t('contacts.you') }}</span>
            </h1>
            <p class="mt-0.5 text-sm text-muted-foreground">
              <span class="select-all">{{ contact.address }}</span>
              <template v-if="domainRoute">
                ·
                <RouterLink :to="domainRoute" class="hover:underline" :title="t('contacts.domain_hint', { domain: contact.domain })">
                  {{ contact.domain }}
                </RouterLink>
              </template>
            </p>
            <p v-if="otherNames.length" class="mt-1 text-xs text-muted-foreground">
              {{ t('contacts.also_named') }}
              <span v-for="(x, i) in otherNames" :key="x.name"><span class="text-foreground">{{ x.name }}</span><span v-if="i < otherNames.length - 1">, </span></span>
            </p>
            <p v-if="contact.related.length" class="mt-1 text-xs text-muted-foreground">
              {{ t('contacts.also_at') }}
              <template v-for="(r, i) in contact.related" :key="r.address">
                <RouterLink :to="contactRoute(r.address)" class="text-foreground hover:underline">{{ r.address }}</RouterLink>
                <span class="tabular-nums"> ({{ n(r.count) }})</span><span v-if="i < contact.related.length - 1">, </span>
              </template>
            </p>
          </div>
          <div class="flex min-w-0 max-w-full flex-wrap items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              :aria-pressed="contact.starred"
              :class="contact.starred ? 'text-amber-500 border-amber-500' : ''"
              data-testid="contact-star"
              @click="toggleStar"
            >
              <Star class="h-4 w-4" :fill="contact.starred ? 'currentColor' : 'none'" />
              <span class="ml-1.5">{{ contact.starred ? t('contacts.starred') : t('contacts.star') }}</span>
            </Button>
            <CategoryMenu :model-value="''" :options="categoryOptions" @select="pickCategory">
              <template #trigger>
                <button
                  type="button"
                  class="inline-flex h-8 items-center gap-2 whitespace-nowrap rounded-sm border border-hairline bg-pearl px-3 text-sm
                    hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  data-testid="contact-category"
                >
                  <Tag class="h-3.5 w-3.5" />
                  {{ t('contacts.categorize') }}
                  <ChevronDown class="h-3.5 w-3.5 text-muted-foreground" />
                </button>
              </template>
            </CategoryMenu>
            <ExportMenu
              :label="t('contacts.export', { count: n(contact.count) }, contact.count)"
              trigger-class="inline-flex h-8 max-w-full items-center gap-2 whitespace-nowrap rounded-sm border border-hairline bg-pearl px-3 text-sm
                hover:bg-accent disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              :disabled="exporter.busy.value"
              testid="contact-export"
              label-class="min-w-0 truncate"
              @pick="exportAll"
            />
            <Button
              variant="outline"
              size="sm"
              :aria-pressed="contact.is_me"
              :title="t('contacts.is_me_hint')"
              :class="contact.is_me ? 'text-primary border-primary' : ''"
              data-testid="contact-me"
              @click="toggleMe"
            >
              <UserRound class="h-4 w-4" />
              <span class="ml-1.5">{{ contact.is_me ? t('contacts.is_me_on') : t('contacts.is_me_action') }}</span>
            </Button>
            <RouterLink
              :to="libraryRoute"
              class="inline-flex h-8 items-center gap-2 whitespace-nowrap rounded-sm border border-hairline bg-pearl px-3 text-sm
                hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Library class="h-3.5 w-3.5" />
              {{ t('contacts.open_library') }}
            </RouterLink>
          </div>
        </div>
      </Card>

      <!-- History at a glance -->
      <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        <Card v-for="tile in tiles" :key="tile.key" class="p-4" :title="tile.title">
          <div class="text-sm text-muted-foreground">{{ tile.label }}</div>
          <div class="mt-1 text-xl font-semibold tabular-nums">{{ tile.value }}</div>
        </Card>
      </div>

      <Card v-if="contact.per_month.length" class="p-4 sm:p-6">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 class="text-base font-semibold">{{ t('contacts.activity') }}</h2>
          <div class="inline-flex rounded-md border border-hairline p-0.5 text-xs" role="group">
            <button
              v-for="m in (['month', 'year'] as const)"
              :key="m"
              type="button"
              class="rounded px-2.5 py-1"
              :class="volumeMode === m ? 'bg-accent font-medium text-foreground' : 'text-muted-foreground hover:text-foreground'"
              :aria-pressed="volumeMode === m"
              @click="volumeMode = m"
            >{{ t(`stats.by_${m}`) }}</button>
          </div>
        </div>
        <VolumeChart class="mt-4" :per-month="contact.per_month" :per-year="contact.per_year" :mode="volumeMode" bars />
      </Card>

      <!-- grid-cols-1, not the implicit auto track: an auto track grows to
           the longest unbroken file name or subject, and the cards with it. -->
      <div class="grid grid-cols-1 gap-6 xl:grid-cols-5 xl:items-start">
        <!-- Conversations -->
        <Card class="min-w-0 p-5 xl:col-span-3">
          <div class="flex flex-wrap items-center gap-3">
            <h2 class="text-base font-semibold">
              {{ t('contacts.conversations') }}
              <span class="ml-1 text-sm font-normal text-muted-foreground tabular-nums">{{ n(threadTotal) }}</span>
            </h2>
            <div class="relative ml-auto w-full max-w-64">
              <Search class="pointer-events-none absolute left-2 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                v-model="searchInput"
                type="search"
                :placeholder="t('contacts.search_within', { name: contact.name || contact.address })"
                :aria-label="t('contacts.search_within', { name: contact.name || contact.address })"
                class="w-full pl-8 pr-8 [&::-webkit-search-cancel-button]:appearance-none"
                data-testid="contact-search"
              />
              <button
                v-if="searchInput"
                type="button"
                :aria-label="t('library.clear_search')"
                class="absolute right-2 top-1/2 inline-flex h-5 w-5 -translate-y-1/2 items-center justify-center rounded-sm
                  text-muted-foreground hover:text-foreground"
                @click="searchInput = ''"
              >
                <X class="h-4 w-4" />
              </button>
            </div>
          </div>
          <ol class="mt-3 grid grid-cols-1 divide-y divide-hairline text-sm" :aria-busy="threadsLoading">
            <li v-if="!threadsLoading && threads.length === 0" class="py-6 text-center text-muted-foreground">
              {{ search ? t('contacts.no_matches') : t('contacts.no_conversations') }}
            </li>
            <li v-for="e in threads" :key="e.sha256">
              <RouterLink
                :to="{ name: 'viewer', params: { sha: e.sha256 } }"
                class="flex items-baseline gap-3 rounded-sm px-2 py-2 hover:bg-accent/60
                  focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                data-testid="contact-thread"
              >
                <span class="min-w-0 flex-1">
                  <span class="flex items-baseline gap-1.5">
                    <span :class="['truncate', readTracking && !e.read ? 'font-semibold' : 'font-medium']">
                      {{ e.subject || t('library.no_subject') }}
                    </span>
                    <span
                      v-if="(e.thread_count ?? 0) > 1"
                      class="shrink-0 rounded-sm border border-hairline bg-pearl px-1 text-xs tabular-nums text-muted-foreground"
                      :title="t('contacts.thread_count', { count: e.thread_count }, e.thread_count ?? 0)"
                    >{{ e.thread_count }}</span>
                    <Paperclip v-if="e.has_attachments" class="h-3.5 w-3.5 shrink-0 self-center text-muted-foreground" />
                  </span>
                  <span class="block truncate text-xs text-muted-foreground">
                    {{ sentByThem(e) ? t('contacts.they_wrote_to', { name: senderName(counterpart(e)) }) : t('contacts.wrote_to_them', { name: senderName(e.from) }) }}
                  </span>
                </span>
                <time
                  class="shrink-0 whitespace-nowrap text-xs text-muted-foreground"
                  :datetime="e.sent_at"
                  :title="formatDateAbsolute(e.sent_at)"
                >{{ formatDate(e.sent_at) }}</time>
              </RouterLink>
            </li>
          </ol>
          <div v-if="threads.length < threadTotal" class="mt-3 flex justify-center">
            <Button variant="outline" size="sm" :disabled="threadsLoading" @click="loadThreads(true)">
              {{ t('contacts.show_more', { count: n(Math.min(THREAD_PAGE, threadTotal - threads.length)) }) }}
            </Button>
          </div>
        </Card>

        <!-- Files they sent -->
        <Card class="min-w-0 p-5 xl:col-span-2">
          <div class="flex items-center gap-3">
            <h2 class="text-base font-semibold">
              {{ t('contacts.files') }}
              <span class="ml-1 text-sm font-normal text-muted-foreground tabular-nums">{{ n(fileTotal) }}</span>
            </h2>
            <RouterLink
              v-if="fileTotal > files.length"
              :to="{ name: 'attachments', query: { sender: contact.address } }"
              class="ml-auto text-sm text-muted-foreground underline hover:text-foreground"
            >{{ t('contacts.files_all') }}</RouterLink>
          </div>
          <p v-if="files.length === 0" class="py-6 text-center text-sm text-muted-foreground">{{ t('contacts.no_files') }}</p>
          <ul v-else class="mt-3 grid grid-cols-1 gap-1 text-sm">
            <li v-for="a in files" :key="`${a.email_sha256}/${a.index}`">
              <button
                type="button"
                aria-haspopup="dialog"
                class="flex w-full items-center gap-2.5 rounded-sm px-2 py-1.5 text-left hover:bg-accent/60
                  focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                data-testid="contact-file"
                @click="openFile(a)"
              >
                <component :is="KIND_ICONS[a.kind]" class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                <span class="min-w-0 flex-1 truncate" :title="fileName(a)">{{ fileName(a) }}</span>
                <span class="shrink-0 whitespace-nowrap text-xs tabular-nums text-muted-foreground">{{ formatBytes(a.size) }}</span>
                <time class="hidden min-w-20 shrink-0 whitespace-nowrap text-right text-xs text-muted-foreground sm:block" :datetime="isoDate(a.sent_at)">
                  {{ formatDay(isoDate(a.sent_at)) }}
                </time>
              </button>
            </li>
          </ul>
        </Card>
      </div>
    </template>
    <p v-else class="text-sm text-muted-foreground">{{ t('library.loading') }}</p>

    <AttachmentPreviewDialog v-model:open="previewOpen" :attachment="previewing" :name="previewing ? fileName(previewing) : ''" />
    <ConfirmDialog
      v-model:open="confirmOpen"
      :title="t('attachments.download_confirm.title')"
      :description="confirming ? t('attachments.download_confirm.body', { name: fileName(confirming), size: formatBytes(confirming.size) }) : ''"
      :confirm-label="t('viewer.download')"
      :cancel-label="t('attachments.download_confirm.cancel')"
      @confirm="confirming && download(confirming)"
    />
    <ConfirmDialog
      v-model:open="categoryConfirmOpen"
      :title="pendingCategory === NO_CATEGORY ? t('contacts.category_clear_title') : t('contacts.category_title', { category: pendingCategoryLabel })"
      :description="contact ? t('contacts.category_body', { count: n(contact.count), name: contact.name || contact.address }, contact.count) : ''"
      :confirm-label="t('contacts.category_apply')"
      :cancel-label="t('attachments.download_confirm.cancel')"
      @confirm="applyCategory"
    />
  </section>
</template>
