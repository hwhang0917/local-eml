<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useStorage } from '@vueuse/core'
import { BookOpenText } from '@lucide/vue'
import { api } from '@/lib/api'
import { canReadAsText, isSVG, previewKind, type PreviewableAttachment } from '@/lib/attachmentPreview'
import type { DocPreviewKind } from '@/lib/docPreview'
import DocumentPreview from '@/components/DocumentPreview.vue'
import ImagePreview from '@/components/ImagePreview.vue'
import ZipPreview from '@/components/ZipPreview.vue'
import TextView from '@/components/TextView.vue'
import CodePreview from '@/components/CodePreview.vue'
import { codePreview } from '@/lib/codePreview'

// Renders one attachment by its preview kind. Used inline in the email
// viewer's attachment tab and inside the attachment browser's preview modal;
// both get every kind previewKind knows about.
//
// Height: renderers size themselves with --preview-h (default 70vh), so a
// container that knows its own height (the modal) can set it instead.
const props = defineProps<{
  sha: string
  attachment: PreviewableAttachment & { index: number }
  /** Shown on its own in a dialog, not in the middle of a page. */
  standalone?: boolean
}>()

const { t } = useI18n()

const kind = computed(() => previewKind(props.attachment))
const code = computed(() => codePreview(props.attachment.filename, props.attachment.content_type, props.attachment.size))
const url = computed(() => api.attachmentURL(props.sha, props.attachment.index, true))

// "Read as text" swaps the drawn preview for its words, which a screen reader
// can follow. The choice sticks, so whoever needs it turns it on only once.
const readAsText = useStorage('attachment-read-as-text', false)
const canSwitch = computed(() => kind.value !== 'readable' && canReadAsText(props.attachment))
const showWords = computed(() => kind.value === 'readable' || (canSwitch.value && readAsText.value))

const text = ref('')
watch(
  () => [props.sha, props.attachment.index, kind.value] as const,
  async ([sha, index, k]) => {
    text.value = ''
    if (k !== 'text') return
    const body = await api.getAttachmentText(sha, index).catch(() => '')
    if (sha === props.sha && index === props.attachment.index) text.value = body
  },
  { immediate: true },
)
</script>

<template>
  <div :class="canSwitch && '[--outer-h:var(--preview-h,70vh)]'">
    <button
      v-if="canSwitch"
      type="button"
      :aria-pressed="readAsText"
      class="mb-2 flex h-8 items-center gap-1.5 rounded-md border px-2.5 text-sm whitespace-nowrap
        focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      :class="readAsText ? 'forced-selected bg-accent font-medium text-foreground' : 'text-muted-foreground hover:bg-accent/60 hover:text-foreground'"
      @click="readAsText = !readAsText"
    >
      <BookOpenText class="h-4 w-4" aria-hidden="true" />
      {{ t('viewer.read_as_text.button') }}
    </button>
    <!-- The switch and the borders take 2.75rem of the height a container
         offers its preview. -->
    <div :class="canSwitch && '[--preview-h:calc(var(--outer-h)-2.75rem)]'">
      <TextView v-if="showWords" :sha="sha" :index="attachment.index" :name="attachment.filename" />
      <ImagePreview v-else-if="kind === 'image'" :key="url" :src="url" :download-url="api.attachmentURL(sha, attachment.index)"
        :name="attachment.filename" :vector="isSVG(attachment)" :standalone="standalone" />
      <iframe v-else-if="kind === 'pdf'" :src="url" :title="attachment.filename"
        class="block h-[var(--preview-h,70vh)] w-full rounded-md border"></iframe>
      <audio v-else-if="kind === 'audio'" controls :src="url" class="w-full"></audio>
      <video v-else-if="kind === 'video'" controls :src="url"
        class="max-h-[var(--preview-h,70vh)] w-full rounded-md border bg-black"></video>
      <pre v-else-if="kind === 'text'"
        class="max-h-[var(--preview-h,50vh)] overflow-auto whitespace-pre-wrap rounded-md border bg-muted/30 p-3 font-mono text-xs">{{ text }}</pre>
      <ZipPreview v-else-if="kind === 'zip'" :sha="sha" :index="attachment.index" />
      <CodePreview v-else-if="(kind === 'code' || kind === 'markdown') && code" :sha="sha" :index="attachment.index" :preview="code" />
      <DocumentPreview v-else-if="kind" :sha="sha" :index="attachment.index" :kind="kind as DocPreviewKind" />
    </div>
  </div>
</template>
