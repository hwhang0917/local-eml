<script setup lang="ts">
// Read-only previews of source code (highlighted, with line numbers) and
// Markdown (rendered, with a switch to its source). highlight.js, marked and
// DOMPurify load on first use, not with the app.
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { api } from '@/lib/api'
import { HIGHLIGHT_MAX_BYTES, decodeText, splitHighlightedLines, type CodePreview } from '@/lib/codePreview'
import { TOKEN_CSS, ensureTokenStyles } from '@/lib/codeTheme'
import { dialogClass } from '@/lib/utils'
import Button from '@/components/ui/Button.vue'

const props = defineProps<{ sha: string; index: number; preview: CodePreview }>()
const { t, n, locale } = useI18n()

type Renderer = typeof import('@/lib/sourceRender')
const renderer = shallowRef<Renderer | null>(null)
const status = ref<'loading' | 'ready' | 'binary' | 'error'>('loading')
const text = ref('')
const mode = ref<'rendered' | 'source'>('rendered')
const wrap = ref(false)
let generation = 0

async function load() {
  const gen = ++generation
  status.value = 'loading'
  text.value = ''
  mode.value = 'rendered'
  try {
    const [bytes, mod] = await Promise.all([
      api.getAttachmentBytes(props.sha, props.index),
      import('@/lib/sourceRender'),
    ])
    if (gen !== generation) return
    const decoded = decodeText(bytes, locale.value)
    renderer.value = mod
    if (decoded === null) {
      status.value = 'binary'
      return
    }
    ensureTokenStyles()
    text.value = decoded
    status.value = 'ready'
  } catch (e) {
    if (gen !== generation) return
    console.warn('code preview failed', e)
    status.value = 'error'
  }
}

const tooLongToColor = computed(() => text.value.length > HIGHLIGHT_MAX_BYTES)
const showingSource = computed(() => props.preview.kind === 'code' || mode.value === 'source')

const lines = computed(() => {
  const r = renderer.value
  if (!r || status.value !== 'ready') return []
  const body = text.value.replace(/\r\n?/g, '\n').replace(/\n$/, '')
  const html = r.highlight(body, tooLongToColor.value ? 'plaintext' : props.preview.language)
  return splitHighlightedLines(html)
})
const codeHTML = computed(() => lines.value.map((l) => `<span class="ln">${l}</span>`).join(''))
const gutter = computed(() => `${String(lines.value.length).length}ch`)

const languageLabel = computed(() =>
  renderer.value?.languageName(props.preview.language) ?? t('viewer.code_preview.plain_text'))

async function copy() {
  try {
    await navigator.clipboard.writeText(text.value)
    toast.success(t('viewer.code_preview.copied'))
  } catch (e) {
    toast.error(t('viewer.code_preview.copy_failed'), { description: String(e) })
  }
}

// --- Markdown: sanitized HTML in a sandboxed, script-less frame. The CSP
// stops it from fetching anything (remote images are already swapped for a
// placeholder); its styles can't reach the app and the app's can't reach it.
const MD_FRAME = `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
<style>
html{color-scheme:light;font-size:16px}
html.dark{color-scheme:dark}
body{margin:0;padding:16px 20px;color:#1d1d1f;background:#fff;font:1rem/1.6 ui-sans-serif,system-ui,-apple-system,"Segoe UI","Apple SD Gothic Neo","Malgun Gothic","Hiragino Sans","Yu Gothic UI",sans-serif;overflow-wrap:anywhere}
.dark body{color:#f5f5f7;background:#1d1d1f}
h1,h2,h3,h4,h5,h6{margin:1.4em 0 .6em;line-height:1.25;font-weight:600}
h1{font-size:1.75em;padding-bottom:.3em;border-bottom:1px solid #e0e0e0}
h2{font-size:1.4em;padding-bottom:.3em;border-bottom:1px solid #e0e0e0}
h3{font-size:1.2em}
body>:first-child{margin-top:0}
p,ul,ol,blockquote,pre,table{margin:0 0 1em}
a{color:#0066cc}
.dark a{color:#2997ff}
code{font:.875em/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;background:rgba(127,127,127,.15);padding:.15em .35em;border-radius:4px}
pre{padding:12px 14px;overflow:auto;background:#f5f5f7;border-radius:8px}
.dark pre{background:#272729}
pre code{background:none;padding:0;font-size:.85em}
blockquote{margin-left:0;padding:0 1em;color:#6e7781;border-left:4px solid #d0d7de}
.dark blockquote{color:#a1a1a6;border-color:#3a3a3c}
table{border-collapse:collapse;display:block;overflow:auto}
th,td{border:1px solid #d0d7de;padding:6px 12px}
.dark th,.dark td,.dark h1,.dark h2{border-color:#3a3a3c}
th{font-weight:600;background:rgba(127,127,127,.08)}
hr{border:0;border-top:1px solid #d0d7de;margin:1.5em 0}
img{max-width:100%}
li>input[type=checkbox]{margin:0 .4em 0 -1.2em}
li:has(>input[type=checkbox]){list-style:none}
.blocked-image{display:inline-block;padding:2px 8px;font-size:.85em;color:#6e7781;border:1px dashed #b0b0b5;border-radius:4px}
${TOKEN_CSS}
</style></head><body></body></html>`
const mdFrame = ref<HTMLIFrameElement | null>(null)

async function frameDocument(frame: HTMLIFrameElement): Promise<Document> {
  // A new frame first holds an already-complete about:blank document; wait
  // for the srcdoc one, or the content lands in a document about to be replaced.
  const ready = () => {
    const doc = frame.contentDocument
    return doc?.URL === 'about:srcdoc' && doc.readyState === 'complete' && !!doc.body
  }
  if (!ready()) await new Promise((r) => frame.addEventListener('load', r, { once: true }))
  return frame.contentDocument!
}

function onFrameClick(e: MouseEvent) {
  const anchor = (e.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null
  if (!anchor) return
  const href = anchor.getAttribute('href') ?? ''
  if (href.startsWith('#')) return
  e.preventDefault()
  // Relative links point into a repository the reader doesn't have.
  if (anchor.protocol !== 'http:' && anchor.protocol !== 'https:') return
  // Same "leaving Local Eml" check as links in an email body. The preview
  // owns its dialog so it works in the viewer and the attachment browser alike.
  pendingLink.value = anchor.href
  linkDialog.value?.showModal()
}

const pendingLink = ref('')
const linkDialog = ref<HTMLDialogElement | null>(null)
function openPendingLink() {
  window.open(pendingLink.value, '_blank', 'noopener,noreferrer')
  linkDialog.value?.close()
}

async function renderMarkdown() {
  const r = renderer.value
  if (!r || props.preview.kind !== 'markdown' || mode.value !== 'rendered' || status.value !== 'ready') return
  await nextTick()
  const frame = mdFrame.value
  if (!frame) return
  const doc = await frameDocument(frame)
  const root = document.documentElement
  doc.documentElement.classList.toggle('dark', root.classList.contains('dark'))
  doc.documentElement.style.fontSize = getComputedStyle(root).fontSize
  doc.body.innerHTML = r.renderMarkdown(text.value, (alt) =>
    alt ? t('viewer.code_preview.image_blocked_alt', { alt }) : t('viewer.code_preview.image_blocked'))
  doc.removeEventListener('click', onFrameClick)
  doc.addEventListener('click', onFrameClick)
  // Grow with the document, up to the height the other previews use.
  frame.style.height = '0px'
  const max = frame.parentElement ? parseFloat(getComputedStyle(frame.parentElement).maxHeight) : NaN
  const cap = Number.isFinite(max) ? max : window.innerHeight * 0.7
  frame.style.height = `${Math.min(doc.documentElement.scrollHeight + 2, cap)}px`
}

watch([status, mode], () => void renderMarkdown(), { flush: 'post' })
// Last, so the immediate first load sees every binding above initialized.
watch(() => [props.sha, props.index], () => void load(), { immediate: true })
onBeforeUnmount(() => { generation++ })
</script>

<template>
  <div class="rounded-md border">
    <p v-if="status === 'loading'" class="p-4 text-sm text-muted-foreground" role="status">
      {{ t('viewer.code_preview.loading') }}
    </p>
    <p v-else-if="status === 'error'" class="p-4 text-sm text-muted-foreground" role="alert">
      {{ t('viewer.code_preview.failed') }}
    </p>
    <p v-else-if="status === 'binary'" class="p-4 text-sm text-muted-foreground" role="alert">
      {{ t('viewer.code_preview.binary') }}
    </p>

    <template v-else>
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1 border-b px-3 py-1.5 text-xs text-muted-foreground">
        <div v-if="preview.kind === 'markdown'" class="flex rounded-md border p-0.5" role="group"
          :aria-label="t('viewer.code_preview.view_mode')">
          <button
            v-for="m in (['rendered', 'source'] as const)"
            :key="m"
            type="button"
            :aria-pressed="mode === m"
            class="rounded-sm px-2 py-0.5"
            :class="mode === m ? 'bg-accent font-medium text-foreground' : 'hover:bg-accent/60'"
            @click="mode = m"
          >{{ t(`viewer.code_preview.${m}`) }}</button>
        </div>
        <span v-else class="font-medium text-foreground">{{ languageLabel }}</span>
        <span v-if="showingSource">{{ t('viewer.code_preview.lines', { count: n(lines.length) }, lines.length) }}</span>
        <span v-if="showingSource && tooLongToColor">{{ t('viewer.code_preview.too_long_to_color') }}</span>
        <span class="flex-1"></span>
        <label v-if="showingSource" class="flex cursor-pointer items-center gap-1.5">
          <input v-model="wrap" type="checkbox" /> {{ t('viewer.code_preview.wrap') }}
        </label>
        <button type="button" class="underline" @click="copy">{{ t('viewer.code_preview.copy') }}</button>
      </div>

      <div v-if="!showingSource" class="max-h-[var(--preview-h,70vh)]">
        <iframe
          ref="mdFrame"
          sandbox="allow-same-origin"
          :srcdoc="MD_FRAME"
          :title="t('viewer.code_preview.frame_title')"
          class="block h-24 w-full rounded-b-md"
        ></iframe>
      </div>
      <div v-else class="max-h-[var(--preview-h,70vh)] overflow-auto rounded-b-md bg-muted/30">
        <!-- highlight.js escapes the text; only its own token spans are HTML. -->
        <pre
          class="code-view py-2 pr-4 font-mono text-xs"
          :class="wrap ? 'whitespace-pre-wrap break-all' : 'w-max min-w-full whitespace-pre'"
          :style="{ '--gutter': gutter }"
        ><code v-html="codeHTML"></code></pre>
      </div>
    </template>

    <dialog ref="linkDialog" aria-labelledby="code-link-dialog-title" :class="dialogClass">
      <div class="space-y-3 p-5">
        <h2 id="code-link-dialog-title" class="font-semibold">{{ t('viewer.external_link.title') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('viewer.external_link.body') }}</p>
        <p class="rounded-sm bg-accent p-2 font-mono text-xs break-all">{{ pendingLink }}</p>
        <div class="flex justify-end gap-2">
          <Button variant="ghost" size="sm" @click="linkDialog?.close()">{{ t('viewer.external_link.cancel') }}</Button>
          <Button size="sm" @click="openPendingLink">{{ t('viewer.external_link.open') }}</Button>
        </div>
      </div>
    </dialog>
  </div>
</template>

<style scoped>
.code-view {
  counter-reset: line;
  tab-size: 4;
}
.code-view :deep(.ln) {
  display: block;
  position: relative;
  min-height: 1lh;
  padding-left: calc(var(--gutter) + 2rem);
}
.code-view :deep(.ln)::before {
  counter-increment: line;
  content: counter(line);
  position: absolute;
  left: 0.75rem;
  width: var(--gutter);
  text-align: right;
  color: var(--muted-foreground);
  opacity: 0.7;
  user-select: none;
}
</style>
