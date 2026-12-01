<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileArchive, Lock } from 'lucide-vue-next'
import { api, ApiError, type ZipListing } from '@/lib/api'
import { formatBytes, formatDate, formatDateAbsolute } from '@/lib/format'
import { splitPath } from '@/lib/zipPreview'
import Highlight from '@/components/ui/Highlight.vue'
import Input from '@/components/ui/Input.vue'

// Lists what's inside a zip attachment. The server reads only the archive's
// table of contents, so password-protected zips list fine: their files just
// can't be opened without the password.
const props = defineProps<{ sha: string; index: number }>()
const { t, n } = useI18n()

// A filter box only pays for itself once the list scrolls.
const FILTER_MIN_FILES = 15

const status = ref<'loading' | 'ready' | 'unreadable' | 'error'>('loading')
const listing = ref<ZipListing | null>(null)
const filter = ref('')
let generation = 0

async function load() {
  const gen = ++generation
  status.value = 'loading'
  listing.value = null
  filter.value = ''
  try {
    const l = await api.getZipEntries(props.sha, props.index)
    if (gen !== generation) return
    listing.value = l
    status.value = 'ready'
  } catch (e) {
    if (gen !== generation) return
    status.value = e instanceof ApiError && e.status === 422 ? 'unreadable' : 'error'
  }
}
watch(() => [props.sha, props.index], load, { immediate: true })

// Folders are implied by their files' paths, so only files are rows.
const files = computed(() => listing.value?.entries.filter((e) => !e.dir) ?? [])
const shown = computed(() => {
  const q = filter.value.trim().toLowerCase()
  return q ? files.value.filter((f) => f.name.toLowerCase().includes(q)) : files.value
})
const allLocked = computed(() => !!listing.value && listing.value.files > 0 && listing.value.encrypted === listing.value.files)
</script>

<template>
  <div class="rounded-md border">
    <p v-if="status === 'loading'" class="p-4 text-sm text-muted-foreground" role="status">
      {{ t('viewer.zip_preview.loading') }}
    </p>
    <p v-else-if="status === 'unreadable'" class="p-4 text-sm text-muted-foreground" role="alert">
      {{ t('viewer.zip_preview.unreadable') }}
    </p>
    <p v-else-if="status === 'error'" class="p-4 text-sm text-muted-foreground" role="alert">
      {{ t('viewer.zip_preview.failed') }}
    </p>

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
            <col class="w-56" />
          </colgroup>
          <thead class="sticky top-0 bg-muted text-xs uppercase text-muted-foreground">
            <tr>
              <th scope="col" class="px-3 py-1.5 text-left font-medium">{{ t('attachments.col.name') }}</th>
              <th scope="col" class="px-3 py-1.5 text-right font-medium">{{ t('attachments.col.size') }}</th>
              <th scope="col" class="px-3 py-1.5 text-left font-medium">{{ t('viewer.zip_preview.modified') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="f in shown" :key="f.name" class="border-t">
              <td class="px-3 py-1.5">
                <span class="flex min-w-0 items-center gap-1.5" :title="f.name">
                  <Lock
                    v-if="f.encrypted"
                    class="h-3.5 w-3.5 shrink-0 text-amber-600 dark:text-amber-400"
                    role="img"
                    :aria-label="t('viewer.zip_preview.locked_file')"
                  />
                  <span class="truncate">
                    <span class="text-muted-foreground"><Highlight :text="splitPath(f.name).dir" :query="filter" /></span>
                    <Highlight :text="splitPath(f.name).base" :query="filter" />
                  </span>
                </span>
              </td>
              <td class="px-3 py-1.5 text-right whitespace-nowrap tabular-nums text-muted-foreground">{{ formatBytes(f.size) }}</td>
              <td class="px-3 py-1.5 whitespace-nowrap text-muted-foreground">
                <time v-if="f.modified" :datetime="f.modified" :title="formatDateAbsolute(f.modified)">{{ formatDate(f.modified) }}</time>
              </td>
            </tr>
            <tr v-if="shown.length === 0">
              <td colspan="3" class="px-3 py-4 text-center text-muted-foreground">{{ t('viewer.zip_preview.no_matches') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="listing.truncated" class="border-t px-3 py-2 text-xs text-muted-foreground">
        {{ t('viewer.zip_preview.truncated', { shown: n(listing.entries.length) }) }}
      </p>
    </template>
  </div>
</template>
