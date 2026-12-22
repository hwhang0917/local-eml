<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '@/lib/api'
import { isSVG, previewKind, type PreviewableAttachment } from '@/lib/attachmentPreview'
import type { DocPreviewKind } from '@/lib/docPreview'
import DocumentPreview from '@/components/DocumentPreview.vue'
import ImagePreview from '@/components/ImagePreview.vue'
import ZipPreview from '@/components/ZipPreview.vue'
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
  /** The file is inside the zip attachment at attachment.index: its pos there. */
  entry?: number
  /** For a zip: the pos of a file inside it to open right away. */
  openEntry?: number
}>()

const kind = computed(() => previewKind(props.attachment))
const code = computed(() => codePreview(props.attachment.filename, props.attachment.content_type, props.attachment.size))
function fileURL(inline: boolean) {
  return props.entry === undefined
    ? api.attachmentURL(props.sha, props.attachment.index, inline)
    : api.zipEntryURL(props.sha, props.attachment.index, props.entry, inline)
}
const url = computed(() => fileURL(true))
const downloadURL = computed(() => fileURL(false))

const text = ref('')
watch(
  () => [url.value, kind.value] as const,
  async ([src, k]) => {
    text.value = ''
    if (k !== 'text') return
    const body = await api.getFileText(src).catch(() => '')
    if (src === url.value) text.value = body
  },
  { immediate: true },
)
</script>

<template>
  <ImagePreview v-if="kind === 'image'" :key="url" :src="url" :download-url="downloadURL"
    :name="attachment.filename" :vector="isSVG(attachment)" :standalone="standalone" />
  <iframe v-else-if="kind === 'pdf'" :src="url" :title="attachment.filename"
    class="block h-[var(--preview-h,70vh)] w-full rounded-md border"></iframe>
  <audio v-else-if="kind === 'audio'" controls :src="url" class="w-full"></audio>
  <video v-else-if="kind === 'video'" controls :src="url"
    class="max-h-[var(--preview-h,70vh)] w-full rounded-md border bg-black"></video>
  <pre v-else-if="kind === 'text'"
    class="max-h-[var(--preview-h,50vh)] overflow-auto whitespace-pre-wrap rounded-md border bg-muted/30 p-3 font-mono text-xs">{{ text }}</pre>
  <ZipPreview v-else-if="kind === 'zip'" :sha="sha" :index="attachment.index" :open-entry="openEntry" :standalone="standalone" />
  <CodePreview v-else-if="(kind === 'code' || kind === 'markdown') && code" :src="downloadURL" :preview="code" />
  <DocumentPreview v-else-if="kind" :src="downloadURL" :kind="kind as DocPreviewKind" />
</template>
