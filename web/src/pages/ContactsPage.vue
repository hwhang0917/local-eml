<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { useDebounceFn } from '@vueuse/core'
import { Send, Star, X } from '@lucide/vue'
import { api, type Contact, type ContactListParams } from '@/lib/api'
import { contactRoute } from '@/lib/contacts'
import { formatDateAbsolute, formatDateCompact } from '@/lib/format'
import { onMailSignal } from '@/composables/useMailEvents'
import { atLeastLg, atLeastMd, atLeastSm } from '@/composables/useWidth'
import { PAGE_SIZES, useListQuery } from '@/composables/useListQuery'
import Input from '@/components/ui/Input.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Highlight from '@/components/ui/Highlight.vue'
import PageNav from '@/components/ui/PageNav.vue'
import SortHeader from '@/components/ui/SortHeader.vue'
import ContactAvatar from '@/components/ContactAvatar.vue'
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from '@/components/ui/select'

// Everyone in the archive, most mail first: who fills it up, and a way in to
// each person's page.

const TYPING_DEBOUNCE_MS = 250
type SortCol = NonNullable<ContactListParams['sort']>
type Order = NonNullable<ContactListParams['order']>

const { t, locale } = useI18n()
const n = (v: number) => v.toLocaleString(locale.value)

const items = ref<Contact[]>([])
const total = ref(0)
const me = ref<string[]>([])
const meGuessed = ref(false)
const loading = ref(false)
const loadError = ref('')
const { param, pushQuery, offset, limit, goPrevPage, goNextPage, setPageSize, pageLabel } = useListQuery('contacts-page-size')

const q = computed(() => param('q'))
const starredOnly = computed(() => param('starred') === '1')
const writtenTo = computed(() => param('written') === '1')
const sort = computed<SortCol>(() => param('sort', 'count') as SortCol)
const order = computed<Order>(() => param('order', sort.value === 'name' ? 'asc' : 'desc') as Order)

const searchInput = ref(q.value)
const pushSearch = useDebounceFn((v: string) => pushQuery({ q: v || undefined, offset: undefined }), TYPING_DEBOUNCE_MS)
watch(searchInput, (v) => {
  if (v !== q.value) pushSearch(v)
})
watch(q, (v) => {
  if (v !== searchInput.value) searchInput.value = v
})

const params = computed<ContactListParams>(() => ({
  q: q.value || undefined,
  starred: starredOnly.value || undefined,
  written_to: writtenTo.value || undefined,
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
    const r = await api.listContacts(params.value)
    if (ticket !== latest) return
    items.value = r.items
    total.value = r.total
    me.value = r.me
    meGuessed.value = r.me_guessed
    loadError.value = ''
  } catch (e) {
    if (ticket !== latest) return
    loadError.value = String(e)
    // With no rows the table itself says so; a toast would only repeat it.
    if (!quiet && items.value.length) toast.error(t('contacts.load_error'), { description: String(e) })
  } finally {
    if (ticket === latest) loading.value = false
  }
}
watch(params, () => load(), { deep: true })
onMounted(() => load())
const refreshSoon = useDebounceFn(() => load(true), 400)
const stopMailSignal = onMailSignal(() => void refreshSoon())
onUnmounted(stopMailSignal)

function setSort(col: SortCol) {
  if (sort.value === col) pushQuery({ sort: col, order: order.value === 'asc' ? 'desc' : 'asc', offset: undefined })
  else pushQuery({ sort: col, order: col === 'name' ? 'asc' : 'desc', offset: undefined })
}

async function toggleStar(c: Contact) {
  const next = !c.starred
  c.starred = next
  try {
    await api.setContactStarred(c.address, next)
    if (starredOnly.value && !next) void load(true)
  } catch (e) {
    c.starred = !next
    toast.error(t('contacts.star_failed'), { description: String(e) })
  }
}

// Each bar is scaled to the busiest contact overall, not the page, so paging
// on doesn't make a quiet sender look busy.
const maxCount = ref(1)
watch(items, (list) => {
  if (offset.value === 0 && sort.value === 'count' && order.value === 'desc' && !q.value && !starredOnly.value) {
    maxCount.value = Math.max(1, list[0]?.count ?? 1)
  } else {
    maxCount.value = Math.max(maxCount.value, ...list.map((c) => c.count), 1)
  }
})

const pageInfo = computed(() => pageLabel(items.value.length, total.value))
// Below sm the last-mail column steps aside so the name keeps its room.
const colCount = computed(() => 3 + Number(atLeastSm.value) + Number(atLeastMd.value) + Number(atLeastLg.value))
</script>

<template>
  <section class="flex-1 min-w-0">
    <div class="mb-4 flex flex-wrap items-center gap-3">
      <h1 class="text-2xl font-semibold tracking-tight">{{ t('contacts.title') }}</h1>
      <p v-if="total > 0" class="text-sm text-muted-foreground tabular-nums">
        {{ t('contacts.summary', { count: n(total) }, total) }}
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
        <PageNav :info="pageInfo" :can-prev="offset > 0" :can-next="offset + limit < total" @prev="goPrevPage" @next="goNextPage" />
      </div>
    </div>

    <div class="mb-4 flex flex-wrap items-center gap-3">
      <div class="relative w-full max-w-72">
        <Input
          v-model="searchInput"
          type="search"
          :placeholder="t('contacts.search_placeholder')"
          :aria-label="t('contacts.search_placeholder')"
          class="w-full pr-8 [&::-webkit-search-cancel-button]:appearance-none"
          data-testid="contacts-search"
        />
        <button
          v-if="searchInput"
          type="button"
          :aria-label="t('library.clear_search')"
          :title="t('library.clear_search')"
          class="absolute right-2 top-1/2 inline-flex h-5 w-5 -translate-y-1/2 items-center justify-center rounded-sm
            text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          @click="searchInput = ''"
        >
          <X class="h-4 w-4" />
        </button>
      </div>
      <Button
        variant="outline"
        size="sm"
        :aria-pressed="starredOnly"
        :class="starredOnly ? 'text-amber-500 border-amber-500' : ''"
        @click="pushQuery({ starred: starredOnly ? undefined : '1', offset: undefined })"
      >
        <Star class="h-4 w-4" :fill="starredOnly ? 'currentColor' : 'none'" />
        <span class="ml-1.5">{{ t('library.starred') }}</span>
      </Button>
      <Button
        variant="outline"
        size="sm"
        :aria-pressed="writtenTo"
        :title="t('contacts.written_to_hint')"
        :class="writtenTo ? 'text-primary border-primary' : ''"
        data-testid="contacts-written-to"
        @click="pushQuery({ written: writtenTo ? undefined : '1', offset: undefined })"
      >
        <Send class="h-4 w-4" />
        <span class="ml-1.5">{{ t('contacts.written_to') }}</span>
      </Button>
    </div>

    <p v-if="me.length" class="mb-3 text-sm text-muted-foreground" data-testid="contacts-me">
      {{ meGuessed ? t('contacts.me_hidden_guessed_count', { count: me.length }, me.length) : t('contacts.me_hidden_count', { count: me.length }, me.length) }}
      <RouterLink :to="{ name: 'settings-my-addresses' }" class="ml-1 underline hover:text-foreground">{{ t('contacts.manage_me') }}</RouterLink>
    </p>

    <Card class="overflow-hidden" :aria-busy="loading">
      <table class="w-full text-sm table-fixed">
        <caption class="sr-only">{{ t('contacts.table_caption') }}</caption>
        <colgroup>
          <col class="w-10" />
          <col />
          <col :class="atLeastMd ? 'w-56' : atLeastSm ? 'w-24' : 'w-20'" />
          <col v-if="atLeastMd" class="w-32" />
          <col v-if="atLeastLg" class="w-32" />
          <col v-if="atLeastSm" class="w-32" />
        </colgroup>
        <thead class="bg-muted/40 text-xs uppercase text-muted-foreground">
          <tr class="h-10">
            <th scope="col" class="px-3 py-2"><span class="sr-only">{{ t('library.starred') }}</span></th>
            <SortHeader :label="t('contacts.col.name')" col="name" :sort="sort" :order="order" @sort="setSort" />
            <SortHeader :label="t('contacts.col.count')" col="count" :sort="sort" :order="order" @sort="setSort" />
            <th v-if="atLeastMd" scope="col" class="px-3 py-2 text-left">{{ t('contacts.col.split') }}</th>
            <SortHeader v-if="atLeastLg" :label="t('contacts.col.first')" col="first" :sort="sort" :order="order" @sort="setSort" />
            <SortHeader v-if="atLeastSm" :label="t('contacts.col.last')" col="recent" :sort="sort" :order="order" @sort="setSort" />
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading && items.length === 0">
            <td :colspan="colCount" class="px-3 py-6 text-center text-muted-foreground">{{ t('library.loading') }}</td>
          </tr>
          <tr v-else-if="items.length === 0 && loadError">
            <td :colspan="colCount" class="px-3 py-6 text-center" role="alert">
              <p class="text-destructive">{{ t('contacts.load_error') }}</p>
              <p class="mt-1 text-xs text-muted-foreground font-mono break-all">{{ loadError }}</p>
              <Button variant="outline" size="sm" class="mt-3" @click="load()">{{ t('viewer.load_error_retry') }}</Button>
            </td>
          </tr>
          <tr v-else-if="items.length === 0">
            <td :colspan="colCount" class="px-3 py-6 text-center text-muted-foreground">
              {{ writtenTo && !me.length ? t('contacts.written_to_no_me') : q || starredOnly || writtenTo ? t('contacts.no_matches') : t('contacts.empty') }}
            </td>
          </tr>
          <tr v-for="c in items" :key="c.address" class="border-t hover:bg-accent/50" data-testid="contact-row">
            <td class="px-3 py-2">
              <button
                type="button"
                :title="c.starred ? t('contacts.unstar') : t('contacts.star')"
                :aria-label="c.starred ? t('contacts.unstar') : t('contacts.star')"
                :class="['inline-flex items-center justify-center h-6 w-6 rounded-sm hover:bg-accent',
                  c.starred ? 'text-amber-500' : 'text-muted-foreground hover:text-foreground']"
                @click="toggleStar(c)"
              >
                <Star class="h-4 w-4" :fill="c.starred ? 'currentColor' : 'none'" />
              </button>
            </td>
            <td class="px-3 py-2">
              <RouterLink
                :to="contactRoute(c.address)"
                class="flex min-w-0 items-center gap-2.5 rounded-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <ContactAvatar :name="c.name" :address="c.address" size="sm" />
                <span class="grid min-w-0">
                  <span class="truncate font-medium hover:underline"><Highlight :text="c.name || c.address" :query="q" /></span>
                  <span v-if="c.name" class="truncate text-xs text-muted-foreground"><Highlight :text="c.address" :query="q" /></span>
                </span>
              </RouterLink>
            </td>
            <td class="px-3 py-2">
              <span class="flex items-center gap-2">
                <span class="w-12 shrink-0 text-right tabular-nums">{{ n(c.count) }}</span>
                <span v-if="atLeastMd" class="h-1.5 flex-1 rounded-full bg-muted" aria-hidden="true">
                  <span class="block h-full rounded-full bg-[var(--series-1)]" :style="{ width: `${Math.max(2, (c.count / maxCount) * 100)}%` }"></span>
                </span>
              </span>
            </td>
            <td v-if="atLeastMd" class="px-3 py-2 whitespace-nowrap text-xs text-muted-foreground tabular-nums">
              {{ t('contacts.split', { from: n(c.from_count), to: n(c.to_count) }) }}
            </td>
            <td v-if="atLeastLg" class="px-3 py-2 whitespace-nowrap text-muted-foreground">
              <time :datetime="c.first_at" :title="formatDateAbsolute(c.first_at)">{{ formatDateCompact(c.first_at) }}</time>
            </td>
            <td v-if="atLeastSm" class="px-3 py-2 whitespace-nowrap text-muted-foreground">
              <time
                :datetime="c.last_at"
                :title="formatDateAbsolute(c.last_at)"
              >{{ formatDateCompact(c.last_at) }}</time>
            </td>
          </tr>
        </tbody>
      </table>
    </Card>

    <div v-if="items.length" class="mt-4 flex justify-end">
      <PageNav bottom :info="pageInfo" :can-prev="offset > 0" :can-next="offset + limit < total" @prev="goPrevPage" @next="goNextPage" />
    </div>
  </section>
</template>
