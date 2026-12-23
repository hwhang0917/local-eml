<script setup lang="ts">
// The words of a PDF, Office or Hangul attachment as ordinary page text: a
// heading per page, slide or sheet, paragraphs, and real tables for sheets, so
// a screen reader can move through it the way it moves through any page.
import { computed, onBeforeUnmount, ref, shallowRef, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Info } from '@lucide/vue'
import { api, ApiError, type AttachmentText, type TextSection } from '@/lib/api'

const props = defineProps<{ sha: string; index: number; name?: string }>()
const { t, n } = useI18n()
const id = useId()

type Status = 'loading' | 'ready' | 'empty' | 'locked' | 'too_large' | 'failed'
const status = ref<Status>('loading')
const content = shallowRef<AttachmentText | null>(null)
let request: AbortController | null = null

async function load() {
  request?.abort()
  const mine = (request = new AbortController())
  status.value = 'loading'
  content.value = null
  try {
    const got = await api.readAttachmentText(props.sha, props.index, mine.signal)
    if (mine.signal.aborted) return
    content.value = got
    status.value = got.sections.some((s) => s.text || s.rows?.length) ? 'ready' : 'empty'
  } catch (e) {
    if (mine.signal.aborted) return
    const code = e instanceof ApiError ? e.status : 0
    status.value = code === 423 ? 'locked' : code === 413 ? 'too_large' : 'failed'
  }
}

const sections = computed(() => (content.value?.sections ?? []).map((s) => ({
  ...s,
  heading: heading(s),
  paragraphs: paragraphs(s),
})))

function heading(s: TextSection): string {
  if (s.kind === 'page') return t('viewer.read_as_text.page', { number: n(s.number ?? 0) })
  if (s.kind === 'slide') return t('viewer.read_as_text.slide', { number: n(s.number ?? 0) })
  if (s.kind === 'sheet') return t('viewer.read_as_text.sheet', { name: s.name ?? n(s.number ?? 0) })
  return ''
}

// A PDF has lines, with a blank one between paragraphs. In every other format
// a line is a whole paragraph.
function paragraphs(s: TextSection): string[] {
  if (!s.text) return []
  return s.text.split(s.kind === 'page' ? /\n{2,}/ : /\n+/).filter((p) => p.trim())
}

// A document is often in another language than the app. Where the script gives
// it away, say so: a screen reader picks its voice by this, and Korean text
// then breaks its lines between words.
function language(text: string): 'ko' | 'ja' | undefined {
  if (/[\uac00-\ud7a3]/.test(text)) return 'ko'
  if (/[\u3041-\u30fa]/.test(text)) return 'ja'
  return undefined
}

watch(() => [props.sha, props.index], () => void load(), { immediate: true })
onBeforeUnmount(() => request?.abort())
</script>

<template>
  <div class="rounded-md border">
    <!-- Always present, so its changes are announced: the text appears far from
         the button that asked for it. -->
    <p role="status" :class="status === 'ready' ? 'sr-only' : 'p-4 text-sm text-muted-foreground'">
      {{ t(`viewer.read_as_text.${status}`) }}
    </p>
    <!-- Focusable, so the keyboard can scroll it. Left and Right scroll wide
         sheets here; they mustn't also turn to the next email. -->
    <div
      v-if="status === 'ready'"
      role="region"
      tabindex="0"
      :aria-label="name ? t('viewer.read_as_text.region', { name }) : t('viewer.read_as_text.region_unnamed')"
      class="max-h-[var(--preview-h,70vh)] overflow-auto rounded-md p-4 focus-visible:outline-none
        focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      @keydown.left.stop
      @keydown.right.stop
    >
      <p class="mb-4 flex items-start gap-1.5 text-xs text-muted-foreground">
        <Info class="mt-px h-3.5 w-3.5 shrink-0" aria-hidden="true" />
        <span>{{ t('viewer.read_as_text.note') }}</span>
      </p>
      <section v-for="(s, i) in sections" :key="i" class="mt-6 first-of-type:mt-0">
        <h2 v-if="s.heading" :id="`${id}-${i}`" class="mb-2 border-b pb-1 text-sm font-semibold">{{ s.heading }}</h2>
        <table v-if="s.rows?.length" class="border-collapse text-sm" :aria-labelledby="`${id}-${i}`">
          <tbody>
            <tr v-for="(row, r) in s.rows" :key="r">
              <td v-for="(cell, c) in row" :key="c" :lang="language(cell)" class="border px-2 py-1 align-top">{{ cell }}</td>
            </tr>
          </tbody>
        </table>
        <template v-else-if="s.paragraphs.length">
          <p
            v-for="(p, k) in s.paragraphs"
            :key="k"
            dir="auto"
            :lang="language(p)"
            class="[&:lang(ko)]:break-keep mb-3 max-w-prose text-base leading-relaxed whitespace-pre-wrap [overflow-wrap:anywhere]"
          >{{ p }}</p>
        </template>
        <p v-else-if="s.kind" class="text-sm text-muted-foreground">{{ t(`viewer.read_as_text.${s.kind}_empty`) }}</p>
      </section>
      <p v-if="content?.truncated" class="mt-4 border-t pt-3 text-sm text-muted-foreground">
        {{ t('viewer.read_as_text.truncated') }}
      </p>
    </div>
  </div>
</template>
