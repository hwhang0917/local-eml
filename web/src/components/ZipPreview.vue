<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Download, FileArchive, Lock } from '@lucide/vue'
import { api, ApiError, type ZipEntry, type ZipListing } from '@/lib/api'
import { asAttachment, zipEntryPreviewKind } from '@/lib/attachmentPreview'
import { formatBytes, formatDate, formatDateAbsolute } from '@/lib/format'
import { ZIP_ENTRY_MAX_BYTES, canOpenEntry, splitPath } from '@/lib/zipPreview'
import { atLeastSm } from '@/composables/useWidth'
import AttachmentPreview from '@/components/AttachmentPreview.vue'
import Highlight from '@/components/ui/Highlight.vue'
import Input from '@/components/ui/Input.vue'

// Lists what's inside a zip attachment, and opens a file in place of the
// list. The list comes from the archive's table of contents alone, so
// password-protected zips list fine: their files just can't be opened without
// the password.
const props = defineProps<{
  sha: string
  index: number
  /** The pos of a file to open right away. */
  openEntry?: number
  /** Shown on its own in a dialog; see AttachmentPreview. */
  standalone?: boolean
}>()
const { t, n } = useI18n()

// A filter box only pays for itself once the list scrolls.
const FILTER_MIN_FILES = 15

const status = ref<'loading' | 'ready' | 'unreadable' | 'error'>('loading')
const listing = ref<ZipListing | null>(null)
const filter = ref('')
const opened = ref<ZipEntry | null>(null)
let generation = 0

async function load() {
  const gen = ++generation
  status.value = 'loading'
  listing.value = null
  filter.value = ''
  opened.value = null
  try {
    const l = await api.getZipEntries(props.sha, props.index)
    if (gen !== generation) return
    listing.value = l
    opened.value = l.entries.find((e) => !e.dir && e.pos === props.openEntry && canPreview(e)) ?? null
    status.value = 'ready'
  } catch (e) {
    if (gen !== generation) return
    status.value = e instanceof ApiError && e.status === 422 ? 'unreadable' : 'error'
  }
}
watch(() => [props.sha, props.index, props.openEntry], load, { immediate: true })

function canPreview(f: ZipEntry) {
  return canOpenEntry(f) && zipEntryPreviewKind(f) !== null
}
function downloadURL(f: ZipEntry) {
  return api.zipEntryURL(props.sha, props.index, f.pos)
}

// The list and the file take each other's place, so move the keyboard focus
// along: to the back button, and back to the file's row.
const root = ref<HTMLElement | null>(null)
async function focusOn(selector: string) {
  await nextTick()
  root.value?.querySelector<HTMLElement>(selector)?.focus()
}
function openFile(f: ZipEntry) {
  opened.value = f
  void focusOn('[data-zip-back]')
}
function backToList() {
  const pos = opened.value?.pos
  opened.value = null
  void focusOn(`[data-zip-file="${pos}"]`)
}

const iconButton = `inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-sm text-muted-foreground
  hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring`

// Folders are implied by their files' paths, so only files are rows.
const files = computed(() => listing.value?.entries.filter((e) => !e.dir) ?? [])
const shown = computed(() => {
  const q = filter.value.trim().toLowerCase()
  return q ? files.value.filter((f) => f.name.toLowerCase().includes(q)) : files.value
})
const allLocked = computed(() => !!listing.value && listing.value.files > 0 && listing.value.encrypted === listing.value.files)
</script>

<template>
  <!-- --zip-file-h is what the bar over an open file, the padding and the
       borders leave of the height. -->
  <div ref="root" class="rounded-md border [--zip-file-h:calc(var(--preview-h,70vh)-4.375rem)]" data-testid="zip-preview">
    <p v-if="status === 'loading'" class="p-4 text-sm text-muted-foreground" role="status">
      {{ t('viewer.zip_preview.loading') }}
    </p>
    <p v-else-if="status === 'unreadable'" class="p-4 text-sm text-muted-foreground" role="alert">
      {{ t('viewer.zip_preview.unreadable') }}
    </p>
    <p v-else-if="status === 'error'" class="p-4 text-sm text-muted-foreground" role="alert">
      {{ t('viewer.zip_preview.failed') }}
    </p>

    <template v-else-if="opened">
      <div class="flex min-w-0 items-center gap-2 border-b px-2 py-1.5 text-sm">
        <button type="button" data-zip-back :class="iconButton" :title="t('viewer.zip_preview.back')"
          :aria-label="t('viewer.zip_preview.back')" @click="backToList">
          <ArrowLeft class="h-4 w-4" />
        </button>
        <span class="min-w-0 flex-1 truncate" :title="opened.name">
          <span class="text-muted-foreground">{{ splitPath(opened.name).dir }}</span>{{ splitPath(opened.name).base }}
        </span>
        <span class="shrink-0 text-xs tabular-nums text-muted-foreground">{{ formatBytes(opened.size) }}</span>
        <a :href="downloadURL(opened)" :class="iconButton" :title="t('viewer.download')"
          :aria-label="t('attachments.download_named', { name: splitPath(opened.name).base })">
          <Download class="h-4 w-4" />
        </a>
      </div>
      <div class="p-3 [--preview-h:var(--zip-file-h)]">
        <AttachmentPreview :key="opened.pos" :sha="sha" :attachment="{ ...asAttachment(opened), index }"
          :entry="opened.pos" :standalone="standalone" />
      </div>
    </template>

    <template v-else-if="listing">
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2 border-b px-3 py-2 text-sm">
        <FileArchive class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        <span class="tabular-nums text-muted-foreground">
          {{ t('viewer.zip_preview.summary', { count: n(listing.files), size: formatBytes(listing.total_size) }, listing.files) }}
        </span>
        <div v-if="files.length >= FILTER_MIN_FILES" class="ml-auto w-full max-w-56">
          <Input
            v-model="filter"
            type="search"
            :placeholder="t('viewer.zip_preview.filter')"
            :aria-label="t('viewer.zip_preview.filter')"
            class="h-8 w-full"
          />
        </div>
      </div>

      <p
        v-if="listing.encrypted > 0"
        class="flex items-start gap-2 border-b bg-amber-50 px-3 py-2 text-sm text-amber-900 dark:bg-amber-400/10 dark:text-amber-200"
      >
        <Lock class="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
        <span v-if="allLocked">{{ t('viewer.zip_preview.locked_all') }}</span>
        <span v-else>{{ t('viewer.zip_preview.locked_some', { count: n(listing.encrypted) }, listing.encrypted) }}</span>
      </p>

      <p v-if="files.length === 0" class="p-4 text-sm text-muted-foreground">{{ t('viewer.zip_preview.empty') }}</p>
      <div v-else class="max-h-[var(--preview-h,50vh)] overflow-auto">
        <table class="w-full table-fixed text-sm">
          <caption class="sr-only">{{ t('viewer.zip_preview.caption') }}</caption>
          <colgroup>
            <col />
            <col class="w-24" />
            <col v-if="atLeastSm" class="w-56" />
            <col class="w-12" />
          </colgroup>
          <thead class="sticky top-0 bg-muted text-xs uppercase text-muted-foreground">
            <tr>
              <th scope="col" class="px-3 py-1.5 text-left font-medium">{{ t('attachments.col.name') }}</th>
              <th scope="col" class="px-3 py-1.5 text-right font-medium">{{ t('attachments.col.size') }}</th>
              <th v-if="atLeastSm" scope="col" class="px-3 py-1.5 text-left font-medium">{{ t('viewer.zip_preview.modified') }}</th>
              <th scope="col"><span class="sr-only">{{ t('attachments.col.actions') }}</span></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="f in shown" :key="f.pos" class="border-t">
              <td class="px-3 py-1.5">
                <span class="flex min-w-0 items-center gap-1.5" :title="f.name">
                  <Lock
                    v-if="f.encrypted"
                    class="h-3.5 w-3.5 shrink-0 text-amber-600 dark:text-amber-400"
                    role="img"
                    :aria-label="t('viewer.zip_preview.locked_file')"
                  />
                  <component
                    :is="canPreview(f) ? 'button' : 'span'"
                    v-bind="canPreview(f) ? { type: 'button', 'data-zip-file': f.pos, onClick: () => openFile(f) } : {}"
                    class="truncate rounded-xs text-left"
                    :class="canPreview(f) && 'hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'"
                  >
                    <span class="text-muted-foreground"><Highlight :text="splitPath(f.name).dir" :query="filter" /></span>
                    <Highlight :text="splitPath(f.name).base" :query="filter" />
                  </component>
                </span>
              </td>
              <td class="px-3 py-1.5 text-right whitespace-nowrap tabular-nums text-muted-foreground">{{ formatBytes(f.size) }}</td>
              <td v-if="atLeastSm" class="px-3 py-1.5 whitespace-nowrap text-muted-foreground">
                <time v-if="f.modified" :datetime="f.modified" :title="formatDateAbsolute(f.modified)">{{ formatDate(f.modified) }}</time>
              </td>
              <td class="py-0.5 pr-3">
                <a v-if="canOpenEntry(f)" :href="downloadURL(f)" :class="iconButton" :title="t('viewer.download')"
                  :aria-label="t('attachments.download_named', { name: splitPath(f.name).base })">
                  <Download class="h-4 w-4" />
                </a>
              </td>
            </tr>
            <tr v-if="shown.length === 0">
              <td :colspan="atLeastSm ? 4 : 3" class="px-3 py-4 text-center text-muted-foreground">{{ t('viewer.zip_preview.no_matches') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="files.some((f) => !f.encrypted && !f.openable)" class="border-t px-3 py-2 text-xs text-muted-foreground">
        {{ t('viewer.zip_preview.cant_open', { max: formatBytes(ZIP_ENTRY_MAX_BYTES) }) }}
      </p>
      <p v-if="listing.truncated" class="border-t px-3 py-2 text-xs text-muted-foreground">
        {{ t('viewer.zip_preview.truncated', { shown: n(listing.entries.length) }) }}
      </p>
    </template>
  </div>
</template>
