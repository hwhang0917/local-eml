<script setup lang="ts">
import { ref, watch, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useEventListener, useStorage } from '@vueuse/core'
import { toast } from 'vue-sonner'
import { ArrowLeftRight, ChevronDown, ChevronLeft, ChevronRight, CircleHelp, Download, ExternalLink, FileWarning, Mail, MailQuestionMark, MailWarning, MailOpen, Printer, Star, Trash2, TriangleAlert, WifiOff } from '@lucide/vue'
import { api, ApiError, quarantined, type Email, type EmailDetailInfo, type EmailFlag, type EmailState, type PartInfo, type PartsManifest } from '@/lib/api'
import { NO_CATEGORY, useCategories } from '@/composables/useCategories'
import { useEmailActions } from '@/composables/useEmailActions'
import { useReadTracking } from '@/composables/useReadTracking'
import { useListContext, type Neighbors } from '@/composables/useListContext'
import { useSession } from '@/composables/useSession'
import { hasModifier, isTypingTarget } from '@/lib/keys'
import { pageTitle } from '@/lib/app'
import { folderLabel } from '@/lib/folders'
import { joinRecipients } from '@/lib/contacts'
import ContactLink from '@/components/ContactLink.vue'
import { returnToLibrary } from '@/lib/libraryReturn'
import { dialogClass } from '@/lib/utils'
import { buildPrintDocument, printDocument } from '@/lib/printEmail'
import { emailZoom } from '@/lib/textSize'
import { emailReadingCSS, readingFont, readingSpacing } from '@/lib/readingFont'
import { saveEml } from '@/lib/saveEml'
import { attachmentName, formatBytes, formatDate, formatDateAbsolute, formatDateCompact, riskFor, senderName, shortSHA } from '@/lib/format'
import ErrorState from '@/components/ErrorState.vue'
import Button from '@/components/ui/Button.vue'
import { FLAG_ICON, flagIcon } from '@/lib/flagIcons'
import CategoryDot from '@/components/ui/CategoryDot.vue'
import CategoryMenu, { type CategoryOption } from '@/components/ui/CategoryMenu.vue'
import Card from '@/components/ui/Card.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import AttachmentPreview from '@/components/AttachmentPreview.vue'
import SignatureNote from '@/components/SignatureNote.vue'
import { previewKind } from '@/lib/attachmentPreview'
import { atLeastSm } from '@/composables/useWidth'

const props = defineProps<{
  sha: string
  /**
   * Shown inside the folder view's reading pane instead of on its own page:
   * no back link or prev/next (the list sits beside it), no arrow keys or
   * page title, and moving to another message is left to the parent.
   */
  embedded?: boolean
}>()
const titleOwnLine = computed(() => props.embedded || !atLeastSm.value)
const emit = defineEmits<{
  /**
   * Embedded only: show this message in the pane instead. folderId, when
   * given, is a folder it is in, for a message outside the current list.
   */
  open: [sha: string, folderId?: number]
  /** Embedded only: the message was deleted. */
  deleted: [sha: string]
  /**
   * The person changed the message's star, read, flag or category here (or
   * undid such a change), so a list beside the pane can update its row.
   */
  changed: [state: EmailState]
  /**
   * A read or spam/phishing change made here has been written on the server
   * (`changed` fires before that, as the toggle is optimistic). Counts that
   * depend on read state, such as the folder tree's unread badges, must be
   * refetched on this, not on `changed`, or they read the old value.
   */
  saved: [sha: string]
}>()
const { t, locale } = useI18n()
const router = useRouter()
const route = useRoute()
const { toggleStar, toggleRead, setCategory: assignCategory } = useEmailActions()
const { enabled: readTracking } = useReadTracking()

const email = ref<EmailDetailInfo | null>(null)

// Report state changes on the loaded message. Loading another message is not
// a change, so only a difference on the same sha is emitted. This catches
// every path that writes these fields: the toolbar, mark-read on open, and
// undo/redo (which sets the field on this same object).
const emailState = computed<EmailState | null>(() => {
  const e = email.value
  return e ? { sha256: e.sha256, starred: e.starred, read: e.read, flag: e.flag, category_id: e.category_id } : null
})
watch(emailState, (now, before) => {
  if (!now || !before || now.sha256 !== before.sha256) return
  if (now.starred === before.starred && now.read === before.read && now.flag === before.flag && now.category_id === before.category_id) return
  emit('changed', now)
})
const parts = ref<PartsManifest | null>(null)
const thread = ref<Email[]>([])
const tab = ref<'html' | 'text' | 'raw' | 'attachments'>('html')
const textBody = ref('')
const rawBody = ref('')
const showRemote = ref(false)
// Offline mode keeps remote images off whatever the checkbox says; the
// server's policy for the message frame blocks them too.
const remoteOn = computed(() => showRemote.value && !isOffline.value)
const error = ref('')
// The address names no message in this library: a deleted email, a mistyped
// or truncated link (the server answers 404 or 400 for those).
const notFound = ref(false)
// Fold state survives navigation — collapsing the metadata once should keep
// the reading space maximised across the whole session.
const showMeta = useStorage('viewer-show-meta', true)
const showThread = useStorage('viewer-show-thread', true)
const pendingLink = ref('')
const linkDialog = ref<HTMLDialogElement | null>(null)
// declared before load(), which the immediate sha watcher runs during setup
const previewIdx = ref<number | null>(null)

const htmlSrc = computed(() =>
  email.value ? api.htmlURL(email.value.sha256, remoteOn.value, locale.value) : '')

// Flagged (spam/phishing) mail is plain text only: no HTML frame, no
// attachments. The server refuses those endpoints too; this just keeps the
// UI honest about it.
const flagged = computed(() => quarantined(email.value?.flag ?? ''))
const riskReasons = computed(() => (email.value ? riskFor(email.value) : []))

const tabs = computed(() => {
  const text = { key: 'text' as const, label: t('viewer.tabs.text') }
  const raw = { key: 'raw' as const, label: t('viewer.tabs.raw') }
  if (flagged.value) return [text, raw]
  return [
    { key: 'html' as const, label: t('viewer.tabs.html') },
    text,
    { key: 'attachments' as const, label: t('viewer.tabs.attachments') + (parts.value ? ` (${parts.value.attachments.length})` : '') },
    raw,
  ]
})

const flagOptions = computed<CategoryOption[]>(() => [
  { value: '', label: t('viewer.flag_') },
  { value: 'spam', label: t('viewer.flag_spam'), icon: FLAG_ICON.spam, iconClass: 'text-amber-500' },
  { value: 'phishing', label: t('viewer.flag_phishing'), icon: FLAG_ICON.phishing, iconClass: 'text-destructive' },
  { value: 'safe', label: t('viewer.flag_safe'), icon: FLAG_ICON.safe, iconClass: 'text-green-600' },
])

// toggleRead, then tell the parent once the server has the new state.
async function setRead(e: EmailDetailInfo, opts: { record?: boolean } = {}) {
  if (await toggleRead(e, opts)) emit('saved', e.sha256)
}

async function setFlag(value: string) {
  if (!email.value) return
  const flag = value as EmailFlag
  const prev = email.value.flag
  if (flag === prev) return
  email.value.flag = flag
  if (quarantined(flag)) tab.value = 'text'
  try {
    await api.setFlag(email.value.sha256, flag)
    emit('saved', email.value.sha256)
    if (!quarantined(flag) && quarantined(prev) && parts.value?.has_html) tab.value = 'html'
  } catch (err) {
    if (email.value) email.value.flag = prev
    toast.error(t('viewer.flag_error'), { description: String(err) })
  }
}

async function load() {
  error.value = ''
  notFound.value = false
  textBody.value = ''
  rawBody.value = ''
  previewIdx.value = null
  try {
    const e = await api.getEmail(props.sha)
    email.value = e
    // Opening a message is what makes it read. Not awaited: the body matters more.
    if (readTracking.value && !e.read && !e.not_indexed) void setRead(e, { record: false })
    if (e.thread_id && !thread.value.some((m) => m.sha256 === e.sha256)) {
      // Moving within the already-loaded conversation keeps the card as-is —
      // clearing and refetching made it unmount and pop back, jolting the page.
      // Not awaited: the card appearing late beats the whole viewer waiting.
      api.getThread(props.sha)
        .then((r) => { thread.value = r.items })
        .catch(() => { thread.value = [] })
    } else if (!e.thread_id) {
      thread.value = []
    }
    // With no file on disk every body endpoint 404s, so stop here and let the
    // template offer to clear the dangling row.
    if (e.blob_missing) {
      parts.value = null
      // Arriving from a raw/text tab would otherwise keep that panel mounted
      // and fire a body fetch that can only 404.
      tab.value = 'html'
      return
    }
    const p = await api.getParts(props.sha)
    parts.value = p
    if (quarantined(e.flag)) tab.value = 'text'
    else if (p.has_html) tab.value = 'html'
    else if (p.has_text) tab.value = 'text'
    else if (p.attachments.length > 0) tab.value = 'attachments'
    else tab.value = 'raw'
    openRequestedAttachment(e, p)
  } catch (err) {
    notFound.value = err instanceof ApiError && (err.status === 404 || err.status === 400)
    error.value = err instanceof Error ? err.message : String(err)
    if (!props.embedded) document.title = pageTitle(notFound.value ? t('viewer.not_found_title') : t('viewer.load_error_title'))
  }
}

watch(() => props.sha, load, { immediate: true })

watch([tab, () => email.value?.sha256], async ([tb, sha]) => {
  if (!sha) return
  try {
    if (tb === 'text' && !textBody.value) textBody.value = await api.getText(sha)
    if (tb === 'raw' && !rawBody.value) rawBody.value = await api.getRaw(sha)
  } catch (err) {
    toast.error(t('viewer.body_load_error'), { description: String(err) })
  }
})

watch(() => email.value?.subject, (subject) => {
  if (!props.embedded) document.title = pageTitle(subject)
})

// Where this message is filed, and its other copies (a@'s Sent copy of what
// b@ received), for the Folder row. Unsorted when it is in no folder.
const uploadsName = computed(() => t('folders.uploads'))
const folderNames = computed(() => (email.value?.folders ?? []).map((f) => folderLabel(f, uploadsName.value)))
const copies = computed(() => (email.value?.copies ?? []).map((c) => ({
  sha: c.sha256,
  label: (c.folders ?? []).map((f) => folderLabel(f, uploadsName.value)).join(', ') || t('folders.unsorted'),
  folderId: c.folders?.[0]?.folder_id,
})))

function openCopy(sha: string, folderId?: number) {
  if (props.embedded) emit('open', sha, folderId)
  else router.push({ name: 'viewer', params: { sha } })
}

// The button promises "back to library", so that is where it must go, even
// after stepping through several emails. See lib/libraryReturn.ts.
function goBack() {
  returnToLibrary(router)
}

// Prev/next inside the list the user came from. The context lives in
// sessionStorage; with none (direct link) the nav simply doesn't render.
const listCtx = useListContext()
const nav = ref<Neighbors | null>(null)
watch(() => props.sha, async (sha) => {
  // Keep the stale nav visible while the new one loads — nulling it made the
  // prev/next controls blink out on every navigation.
  try {
    nav.value = await listCtx.neighbors(sha)
  } catch {
    nav.value = null
  }
}, { immediate: true })

function goSibling(target: Email | null, delta: number) {
  if (!target) return
  listCtx.shift(delta)
  // replace, so Back still returns to the library in one step
  router.replace({ name: 'viewer', params: { sha: target.sha256 } })
}

function overlayOpen(): boolean {
  return !!document.fullscreenElement ||
    !!document.querySelector('dialog[open], [role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"]')
}

function onKeydown(e: KeyboardEvent) {
  // Ctrl/Cmd+P prints the message, not the app page with its clipped frame.
  // In the folder view's pane the list owns the arrow keys.
  if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'p') {
    if (!canPrint.value) return
    e.preventDefault()
    void printEmail()
    return
  }
  if (props.embedded || hasModifier(e) || isTypingTarget(e)) return
  // u (as in Gmail) or Esc goes back to the library. Esc belongs to an open
  // dialog, menu or full-screen preview first: those close, the page stays.
  if (e.key === 'u' || (e.key === 'Escape' && !e.defaultPrevented && !overlayOpen())) {
    e.preventDefault()
    goBack()
    return
  }
  if (!nav.value) return
  if (e.key === 'ArrowLeft') goSibling(nav.value.prev, -1)
  else if (e.key === 'ArrowRight') goSibling(nav.value.next, 1)
}
useEventListener(window, 'keydown', onKeydown)

// The message iframe is sandboxed without allow-scripts, so a link click would
// otherwise navigate the iframe itself and render the remote site inside the
// viewer. The frame is same-origin, so the parent can listen on its document
// and hand external links to a confirmation dialog instead.
const htmlFrame = ref<HTMLIFrameElement | null>(null)

function onHtmlFrameLoad(e: Event) {
  const doc = (e.target as HTMLIFrameElement).contentDocument
  doc?.addEventListener('click', onIframeClick)
  applyEmailZoom()
}

// HTML emails carry their own px sizes, so the root font-size doesn't reach
// them. Zoom the frame's document by the Text size setting instead, relative
// to the default (M): at M emails look as the sender made them.
function applyEmailZoom() {
  const doc = htmlFrame.value?.contentDocument
  const root = doc?.documentElement
  if (!doc || !root) return
  root.style.zoom = emailZoom.value === 1 ? '' : String(emailZoom.value)
  // Font and spacing from Settings → Appearance, as one style element the
  // email's own CSS can't outrank (!important, appended last).
  let style = doc.getElementById('local-eml-reading') as HTMLStyleElement | null
  const css = emailReadingCSS()
  if (!css) {
    style?.remove()
    return
  }
  if (!style) {
    style = doc.createElement('style')
    style.id = 'local-eml-reading'
    ;(doc.head ?? root).appendChild(style)
  }
  style.textContent = css
}
watch([emailZoom, readingFont, readingSpacing], applyEmailZoom)

function onIframeClick(e: MouseEvent) {
  const anchor = (e.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null
  if (!anchor) return
  // mailto:/tel: are handed to the OS and never navigate the frame.
  if (anchor.protocol !== 'http:' && anchor.protocol !== 'https:') return
  e.preventDefault()
  pendingLink.value = anchor.href
  linkDialog.value?.showModal()
}

function openPendingLink() {
  window.open(pendingLink.value, '_blank', 'noopener,noreferrer')
  linkDialog.value?.close()
}

const repairing = ref(false)
const indexDialog = ref<HTMLDialogElement | null>(null)

// flush: 'post' — the dialog element only exists once the email has rendered.
watch(
  () => email.value?.not_indexed,
  (orphaned) => {
    if (orphaned) indexDialog.value?.showModal()
  },
  { flush: 'post' },
)

async function deleteDangling() {
  repairing.value = true
  try {
    await api.deleteEmail(props.sha)
    router.push({ name: 'library' })
  } catch (err) {
    error.value = String(err)
  } finally {
    repairing.value = false
  }
}

// Deleting from the toolbar. Afterwards the viewer moves on the way a mail
// client does: to the next message in the list it came from, else the
// previous one, else back to the library.
const deleteConfirmOpen = ref(false)
const deleting = ref(false)
const { canDeleteMail: canDelete, isOffline } = useSession()

async function deleteThis() {
  if (deleting.value) return
  deleting.value = true
  const next = nav.value?.next ?? null
  const prev = nav.value?.prev ?? null
  try {
    // The bulk endpoint removes the row and its .eml file; deleteEmail only
    // clears rows whose file is already gone. threads=false: just this one.
    await api.bulkEmails('delete', [props.sha], false)
  } catch (err) {
    toast.error(t('viewer.delete_error'), { description: String(err) })
    return
  } finally {
    deleting.value = false
  }
  toast.success(t('viewer.delete_done'))
  if (props.embedded) {
    emit('deleted', props.sha)
    return
  }
  // The list shrank by one, so the next message now sits at this index.
  if (next) router.replace({ name: 'viewer', params: { sha: next.sha256 } })
  else if (prev) goSibling(prev, -1)
  else goBack()
}

async function indexOrphan() {
  repairing.value = true
  try {
    await api.indexEmail(props.sha)
    indexDialog.value?.close()
    await load()
  } catch (err) {
    error.value = String(err)
  } finally {
    repairing.value = false
  }
}

// --- downloading the original .eml ---
const downloading = ref(false)
const canDownload = computed(() => !!email.value && !email.value.blob_missing)

async function downloadEml() {
  const e = email.value
  if (!e || downloading.value) return
  downloading.value = true
  try {
    const result = await saveEml(e.sha256, e.subject, t('viewer.download_type'))
    if (result === 'saved') toast.success(t('viewer.download_done'))
  } catch (err) {
    toast.error(t('viewer.download_error'), { description: String(err) })
  } finally {
    downloading.value = false
  }
}

// --- printing ---
const printing = ref(false)
const canPrint = computed(() => !!email.value && !email.value.blob_missing && !!parts.value)

// Prints what is being read: the plain-text or raw tab prints that, any other
// tab the HTML body (plain text when there is none, or the mail is flagged).
async function printEmail() {
  const e = email.value
  const p = parts.value
  if (!e || !p || printing.value) return
  printing.value = true
  try {
    const useHTML = !flagged.value && p.has_html && tab.value !== 'text' && tab.value !== 'raw'
    let html: string | null = null
    let text = ''
    if (useHTML) {
      html = await api.getHTML(e.sha256, remoteOn.value, locale.value)
    } else if (tab.value === 'raw') {
      text = rawBody.value || await api.getRaw(e.sha256)
    } else {
      text = textBody.value || (p.has_text ? await api.getText(e.sha256) : '')
    }
    const doc = buildPrintDocument({
      lang: locale.value,
      subject: e.subject || t('library.no_subject'),
      fields: [
        { label: t('viewer.from'), value: e.from },
        { label: t('viewer.to'), value: e.to.join(', ') },
        { label: t('viewer.cc'), value: e.cc.join(', ') },
        { label: t('viewer.date'), value: formatDateAbsolute(e.sent_at) },
      ],
      attachmentsLabel: t('viewer.tabs.attachments'),
      // Flagged mail has its attachments withheld, so they aren't listed either.
      attachments: flagged.value ? [] : p.attachments.map((a) => ({
        name: attachmentName(a),
        detail: formatBytes(a.size),
      })),
      html,
      text,
    }, remoteOn.value)
    await printDocument(doc)
  } catch (err) {
    toast.error(t('viewer.print_error'), { description: String(err) })
  } finally {
    printing.value = false
  }
}

const { byId, labelFor, options: assignOptions, load: loadCategories } = useCategories()
onMounted(loadCategories)

const currentCategory = computed(() =>
  email.value?.category_id ? byId.value.get(email.value.category_id) : undefined,
)

// --- attachment inline preview ---
// The attachment browser links here with ?tab=attachments&att=<index>: land
// on that tab with the attachment's preview already open.
function openRequestedAttachment(e: Email, p: PartsManifest) {
  if (route.query.tab !== 'attachments' || quarantined(e.flag) || p.attachments.length === 0) return
  tab.value = 'attachments'
  const a = p.attachments.find((x) => String(x.index) === route.query.att)
  if (a && previewKind(a)) togglePreview(a)
}

function togglePreview(a: PartInfo) {
  if (previewIdx.value === a.index) {
    previewIdx.value = null
    return
  }
  previewIdx.value = a.index
}
</script>

<template>
  <ErrorState
    v-if="error && notFound"
    :icon="MailQuestionMark"
    :title="t('viewer.not_found_title')"
    :body="t('viewer.not_found_body')"
  >
    <Button v-if="!embedded" @click="goBack">{{ t('not_found.to_library') }}</Button>
  </ErrorState>
  <ErrorState
    v-else-if="error"
    :icon="MailWarning"
    :title="t('viewer.load_error_title')"
    :body="t('viewer.load_error_body')"
    :detail="error"
  >
    <Button variant="secondary" @click="load">{{ t('viewer.load_error_retry') }}</Button>
    <Button v-if="!embedded" @click="goBack">{{ t('not_found.to_library') }}</Button>
  </ErrorState>

  <div v-else-if="email" class="space-y-4">
    <!-- min-h-7 matches the nav buttons, so the row keeps its height when the
         prev/next nav hides (direct links, thread jumps outside the list ctx). -->
    <div v-if="embedded" class="flex min-h-7 items-center justify-end">
      <RouterLink
        :to="{ name: 'viewer', params: { sha: email.sha256 } }"
        class="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
        data-testid="pane-open-full"
      >
        <ExternalLink class="h-3.5 w-3.5" />
        {{ t('folders.open_full') }}
      </RouterLink>
    </div>
    <div v-else class="flex min-h-7 items-center gap-2">
      <button
        type="button"
        @click="goBack"
        class="inline-flex items-center text-sm text-muted-foreground hover:text-foreground"
      >
        {{ t('viewer.back') }}
      </button>
      <div v-if="nav" class="ml-auto flex items-center gap-1 text-sm text-muted-foreground">
        <span class="mr-1 tabular-nums">{{ t('viewer.position', { index: nav.index + 1, total: nav.total }) }}</span>
        <button
          type="button"
          :disabled="!nav.prev"
          :title="t('viewer.prev')"
          :aria-label="t('viewer.prev')"
          class="inline-flex h-7 w-7 items-center justify-center rounded-sm hover:bg-accent hover:text-foreground
            disabled:pointer-events-none disabled:opacity-40"
          @click="goSibling(nav.prev, -1)"
        >
          <ChevronLeft class="h-4 w-4" />
        </button>
        <button
          type="button"
          :disabled="!nav.next"
          :title="t('viewer.next')"
          :aria-label="t('viewer.next')"
          class="inline-flex h-7 w-7 items-center justify-center rounded-sm hover:bg-accent hover:text-foreground
            disabled:pointer-events-none disabled:opacity-40"
          @click="goSibling(nav.next, 1)"
        >
          <ChevronRight class="h-4 w-4" />
        </button>
      </div>
    </div>

    <Card class="p-4 sm:p-5">
      <div :class="['flex items-start gap-3', titleOwnLine ? 'flex-wrap' : '', showMeta ? 'mb-3' : '']">
        <!-- In the narrower reading pane (or a narrow window) the title takes
             its own line and the actions wrap under it, rather than squeezing
             it to a few words. -->
        <h1 :class="['text-xl font-semibold flex-1 min-w-0 break-words break-keep', titleOwnLine ? 'basis-full' : '']">
          {{ email.subject || t('library.no_subject') }}
          <!-- One inline-flex wrapper so the icon centres on the hash text
               rather than the h1's much taller line box. -->
          <span class="ml-1.5 inline-flex items-center gap-1.5 align-middle whitespace-nowrap text-xs font-normal text-muted-foreground">
            <span :title="email.sha256">({{ shortSHA(email.sha256) }})</span>
            <span
              role="img"
              :title="t('viewer.sha_help')"
              :aria-label="t('viewer.sha_help')"
              class="inline-flex"
            >
              <CircleHelp class="h-3.5 w-3.5" />
            </span>
          </span>
        </h1>
        <CategoryMenu
          v-if="!email.blob_missing"
          :model-value="email.category_id ? String(email.category_id) : NO_CATEGORY"
          :options="assignOptions"
          @select="(v) => assignCategory(email!, v)"
        >
          <template #trigger>
            <button
              type="button"
              class="inline-flex h-8 shrink-0 items-center gap-2 rounded-sm px-2 text-sm hover:bg-accent"
            >
              <CategoryDot :color="currentCategory?.color" :name="currentCategory ? labelFor(currentCategory) : undefined" />
              <span :class="currentCategory ? '' : 'text-muted-foreground'">
                {{ currentCategory ? labelFor(currentCategory) : t('library.category_none') }}
              </span>
            </button>
          </template>
        </CategoryMenu>
        <CategoryMenu
          v-if="!email.blob_missing"
          :model-value="email.flag"
          :options="flagOptions"
          @select="setFlag"
        >
          <template #trigger>
            <button
              type="button"
              :title="t('viewer.flag_menu')"
              :aria-label="t('viewer.flag_menu')"
              :class="['inline-flex items-center justify-center h-8 w-8 rounded-sm hover:bg-accent shrink-0',
                email.flag === 'phishing' ? 'text-destructive'
                  : email.flag === 'spam' ? 'text-amber-500'
                    : email.flag === 'safe' ? 'text-green-600' : 'text-muted-foreground hover:text-foreground']"
            >
              <component :is="flagIcon(email.flag)" class="h-5 w-5" />
            </button>
          </template>
        </CategoryMenu>
        <button
          type="button"
          :title="email.starred ? t('library.unstar') : t('library.star')"
          :aria-label="email.starred ? t('library.unstar') : t('library.star')"
          :class="['inline-flex items-center justify-center h-8 w-8 rounded-sm hover:bg-accent shrink-0',
            email.starred ? 'text-amber-500' : 'text-muted-foreground hover:text-foreground']"
          @click="toggleStar(email)"
        >
          <Star class="h-5 w-5" :fill="email.starred ? 'currentColor' : 'none'" />
        </button>
        <button
          v-if="readTracking && !email.not_indexed"
          type="button"
          :title="email.read ? t('viewer.mark_unread') : t('viewer.mark_read')"
          :aria-label="email.read ? t('viewer.mark_unread') : t('viewer.mark_read')"
          :class="['inline-flex items-center justify-center h-8 w-8 rounded-sm hover:bg-accent shrink-0',
            email.read ? 'text-muted-foreground hover:text-foreground' : 'text-primary']"
          @click="setRead(email)"
        >
          <component :is="email.read ? MailOpen : Mail" class="h-5 w-5" />
        </button>
        <button
          v-if="canDownload"
          type="button"
          :title="t('viewer.download_eml')"
          :aria-label="t('viewer.download_eml')"
          :disabled="downloading"
          class="inline-flex items-center justify-center h-8 w-8 rounded-sm hover:bg-accent shrink-0
            text-muted-foreground hover:text-foreground disabled:opacity-50"
          data-testid="viewer-download"
          @click="downloadEml"
        >
          <Download class="h-5 w-5" />
        </button>
        <button
          v-if="canPrint"
          type="button"
          :title="t('viewer.print')"
          :aria-label="t('viewer.print')"
          :disabled="printing"
          class="inline-flex items-center justify-center h-8 w-8 rounded-sm hover:bg-accent shrink-0
            text-muted-foreground hover:text-foreground disabled:opacity-50"
          data-testid="viewer-print"
          @click="printEmail"
        >
          <Printer class="h-5 w-5" />
        </button>
        <button
          v-if="canDelete"
          type="button"
          :title="t('viewer.delete')"
          :aria-label="t('viewer.delete')"
          :disabled="deleting"
          class="inline-flex items-center justify-center h-8 w-8 rounded-sm hover:bg-accent shrink-0
            text-muted-foreground hover:text-destructive disabled:opacity-50"
          data-testid="viewer-delete"
          @click="deleteConfirmOpen = true"
        >
          <Trash2 class="h-5 w-5" />
        </button>
        <button
          type="button"
          :title="t('viewer.toggle_details')"
          :aria-label="t('viewer.toggle_details')"
          :aria-expanded="showMeta"
          class="inline-flex items-center justify-center h-8 w-8 rounded-sm hover:bg-accent shrink-0
            text-muted-foreground hover:text-foreground"
          @click="showMeta = !showMeta"
        >
          <ChevronDown :class="['h-4 w-4 transition-transform', showMeta ? '' : '-rotate-90']" />
        </button>
      </div>
      <dl v-show="showMeta" class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm [&_dd]:break-words">
        <dt class="text-muted-foreground">{{ t('viewer.from') }}</dt><dd><ContactLink :header="email.from" /></dd>
        <dt class="text-muted-foreground">{{ t('viewer.to') }}</dt>
        <dd>
          <template v-for="(r, i) in joinRecipients(email.to)" :key="i"><ContactLink :header="r" /><span v-if="i < joinRecipients(email.to).length - 1">, </span></template>
        </dd>
        <dt v-if="email.cc.length" class="text-muted-foreground">{{ t('viewer.cc') }}</dt>
        <dd v-if="email.cc.length">
          <template v-for="(r, i) in joinRecipients(email.cc)" :key="i"><ContactLink :header="r" /><span v-if="i < joinRecipients(email.cc).length - 1">, </span></template>
        </dd>
        <dt class="text-muted-foreground">{{ t('viewer.date') }}</dt><dd>{{ formatDateAbsolute(email.sent_at) }}</dd>
        <dt class="text-muted-foreground">{{ t('viewer.size') }}</dt><dd>{{ formatBytes(email.size_bytes) }}</dd>
        <template v-if="!email.not_indexed">
          <dt class="text-muted-foreground">{{ t('folders.folder') }}</dt>
          <dd data-testid="viewer-folders">{{ folderNames.length ? folderNames.join(', ') : t('folders.unsorted') }}</dd>
        </template>
      </dl>
      <div v-if="showMeta && copies.length" class="mt-3 space-y-1">
        <button
          v-for="c in copies"
          :key="c.sha"
          type="button"
          class="flex w-full items-center gap-2 rounded-md border border-dashed px-3 py-1.5 text-left text-sm text-primary hover:bg-accent"
          data-testid="viewer-copy"
          @click="openCopy(c.sha, c.folderId)"
        >
          <ArrowLeftRight class="h-3.5 w-3.5 shrink-0" />
          <span class="min-w-0 truncate">{{ t('folders.other_copy') }} <span class="font-medium">{{ c.label }}</span></span>
        </button>
      </div>
      <SignatureNote
        v-if="email.signature && !email.blob_missing"
        :sha="email.sha256"
        :kind="email.signature"
        class="mt-3"
      />
    </Card>

    <Card v-if="thread.length > 1" class="p-4">
      <div class="flex items-center gap-3">
        <h2 class="flex-1 text-sm font-semibold">{{ t('viewer.conversation', { count: thread.length }) }}</h2>
        <button
          type="button"
          :title="t('viewer.toggle_thread')"
          :aria-label="t('viewer.toggle_thread')"
          :aria-expanded="showThread"
          class="inline-flex items-center justify-center h-8 w-8 rounded-sm hover:bg-accent shrink-0
            text-muted-foreground hover:text-foreground"
          @click="showThread = !showThread"
        >
          <ChevronDown :class="['h-4 w-4 transition-transform', showThread ? '' : '-rotate-90']" />
        </button>
      </div>
      <ol v-show="showThread" class="mt-2 space-y-0.5 text-sm">
        <li v-for="m in thread" :key="m.sha256">
          <RouterLink
            :to="{ name: 'viewer', params: { sha: m.sha256 } }"
            :aria-current="m.sha256 === email.sha256 ? 'page' : undefined"
            @click="(ev: MouseEvent) => { if (embedded && !(ev.ctrlKey || ev.metaKey || ev.shiftKey || ev.button !== 0)) { ev.preventDefault(); emit('open', m.sha256) } }"
            :class="['flex items-baseline gap-3 rounded-sm px-2 py-1 hover:bg-accent/60',
              m.sha256 === email.sha256 ? 'bg-accent' : '']"
          >
            <span class="w-20 sm:w-28 shrink-0 truncate" :title="m.from">{{ senderName(m.from) || m.from }}</span>
            <span class="min-w-0 flex-1 truncate" :class="m.sha256 === email.sha256 ? '' : 'text-muted-foreground'">
              {{ m.subject || t('library.no_subject') }}
            </span>
            <span class="shrink-0 whitespace-nowrap text-xs text-muted-foreground" :title="atLeastSm ? undefined : formatDateAbsolute(m.sent_at)">{{ atLeastSm ? formatDate(m.sent_at) : formatDateCompact(m.sent_at) }}</span>
          </RouterLink>
        </li>
      </ol>
    </Card>

    <div
      v-if="riskReasons.length"
      role="alert"
      class="flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/10 p-3 text-sm text-amber-900 dark:text-amber-200"
    >
      <TriangleAlert class="mt-0.5 h-4 w-4 shrink-0" />
      <div class="min-w-0 flex-1">
        <p class="font-medium">{{ t('risk.title') }}</p>
        <ul class="mt-1 list-disc space-y-0.5 pl-5">
          <li v-for="(r, i) in riskReasons" :key="i">
            {{ t(`risk.${r.code}`) }}<code v-if="r.detail" class="ml-1.5 break-all rounded-sm bg-background/60 px-1 text-xs">{{ r.detail }}</code>
          </li>
        </ul>
        <p class="mt-1.5 text-xs opacity-80">{{ t('risk.hint') }}</p>
      </div>
      <div class="flex shrink-0 flex-col gap-1.5 sm:flex-row">
        <Button size="sm" variant="outline" @click="setFlag('safe')">
          {{ t('risk.flag_safe') }}
        </Button>
        <Button size="sm" variant="destructive" @click="setFlag('phishing')">
          {{ t('risk.flag_phishing') }}
        </Button>
      </div>
    </div>

    <div
      v-if="flagged"
      role="alert"
      :class="['flex items-start gap-3 rounded-lg border p-3 text-sm',
        email.flag === 'phishing' ? 'border-destructive/40 bg-destructive/10 text-destructive'
          : 'border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-300']"
    >
      <component :is="flagIcon(email.flag)" class="mt-0.5 h-4 w-4 shrink-0" />
      <span>{{ t('viewer.flag_banner', { flag: t(`viewer.flag_${email.flag}`) }) }}</span>
    </div>

    <Card v-if="email.blob_missing" class="p-6">
      <div class="flex items-start gap-4">
        <FileWarning class="mt-0.5 h-6 w-6 shrink-0 text-destructive" />
        <div class="flex-1 space-y-2">
          <h2 class="font-semibold">{{ t('viewer.missing_file.title') }}</h2>
          <p class="text-sm text-muted-foreground">{{ t('viewer.missing_file.body') }}</p>
          <p class="rounded-sm bg-accent p-2 font-mono text-xs break-all">
            {{ email.filename || `${email.sha256}.eml` }}
          </p>
          <p class="text-sm">{{ t('viewer.missing_file.question') }}</p>
          <div class="flex gap-2 pt-1">
            <Button variant="destructive" size="sm" :disabled="repairing" @click="deleteDangling">
              {{ t('viewer.missing_file.confirm') }}
            </Button>
            <Button variant="ghost" size="sm" :disabled="repairing" @click="goBack">
              {{ t('viewer.missing_file.decline') }}
            </Button>
          </div>
        </div>
      </div>
    </Card>

    <div v-else class="flex flex-wrap items-center gap-1 border-b" role="tablist">
      <button v-for="tb in tabs" :key="tb.key" type="button" role="tab"
        :aria-selected="tab === tb.key" @click="tab = tb.key"
        :class="['px-3 py-2 text-sm border-b-2 -mb-px',
          tab === tb.key ? 'border-foreground' : 'border-transparent text-muted-foreground hover:text-foreground']">
        {{ tb.label }}
      </button>
      <div class="ml-auto flex items-center gap-2 pb-1" v-if="tab === 'html'">
        <span v-if="isOffline" class="text-xs text-muted-foreground flex items-center gap-1"
              :title="t('offline.remote_images_hint')" data-testid="remote-offline">
          <WifiOff class="h-3.5 w-3.5" aria-hidden="true" /> {{ t('offline.remote_images') }}
        </span>
        <label v-else class="text-xs text-muted-foreground flex items-center gap-1 cursor-pointer">
          <input type="checkbox" v-model="showRemote" /> {{ t('viewer.load_remote') }}
        </label>
      </div>
    </div>

    <div v-if="!email.blob_missing && tab === 'html'" role="tabpanel" class="border rounded-lg overflow-hidden bg-white">
      <!-- Keyed on the URL: changing src on a live iframe adds a browser history
           entry per email, so Back (and "Back to library") would step through
           earlier emails. A fresh iframe's first load adds none. -->
      <iframe v-if="parts?.has_html" ref="htmlFrame" :key="htmlSrc" :src="htmlSrc" sandbox="allow-same-origin"
        :title="t('viewer.html_frame_title', { subject: email.subject || t('library.no_subject') })"
        :class="['w-full', embedded ? 'h-[60vh]' : 'h-[70vh]']" referrerpolicy="no-referrer" @load="onHtmlFrameLoad"></iframe>
      <p v-else class="p-6 text-muted-foreground">{{ t('viewer.no_html') }}</p>
    </div>

    <Card v-else-if="tab === 'text'" role="tabpanel" class="p-4">
      <pre v-if="parts?.has_text" class="whitespace-pre-wrap font-mono text-sm">{{ textBody }}</pre>
      <p v-else class="text-muted-foreground">{{ t('viewer.no_text') }}</p>
    </Card>

    <Card v-else-if="tab === 'raw'" role="tabpanel" class="p-4">
      <pre class="whitespace-pre-wrap font-mono text-xs max-h-[70vh] overflow-auto">{{ rawBody }}</pre>
    </Card>

    <Card v-else-if="tab === 'attachments'" role="tabpanel" class="p-4">
      <ul v-if="parts && parts.attachments.length" class="divide-y">
        <li v-for="a in parts.attachments" :key="a.index" class="py-2">
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span class="min-w-0 flex-1 basis-40 font-medium [overflow-wrap:anywhere]">{{ attachmentName(a) }}</span>
            <span class="text-xs text-muted-foreground">{{ a.content_type }}</span>
            <span class="text-xs text-muted-foreground">{{ formatBytes(a.size) }}</span>
            <button
              v-if="previewKind(a)"
              type="button"
              :aria-expanded="previewIdx === a.index"
              class="whitespace-nowrap text-sm underline"
              @click="togglePreview(a)"
            >
              {{ previewIdx === a.index ? t('viewer.preview_hide') : t('viewer.preview') }}
            </button>
            <a :href="api.attachmentURL(email.sha256, a.index)" target="_blank"
              class="whitespace-nowrap text-sm underline">{{ t('viewer.download') }}</a>
          </div>
          <div v-if="previewIdx === a.index" class="mt-3">
            <AttachmentPreview :sha="email.sha256" :attachment="a" />
          </div>
        </li>
      </ul>
      <p v-else class="text-muted-foreground">{{ t('viewer.no_attachments') }}</p>
    </Card>

    <dialog ref="indexDialog" aria-labelledby="index-dialog-title" :class="dialogClass">
      <div class="space-y-3 p-5">
        <h2 id="index-dialog-title" class="font-semibold">{{ t('viewer.not_indexed.title') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('viewer.not_indexed.body') }}</p>
        <div class="flex justify-end gap-2">
          <Button variant="ghost" size="sm" :disabled="repairing" @click="indexDialog?.close()">
            {{ t('viewer.not_indexed.decline') }}
          </Button>
          <Button size="sm" :disabled="repairing" @click="indexOrphan">
            {{ t('viewer.not_indexed.confirm') }}
          </Button>
        </div>
      </div>
    </dialog>

    <ConfirmDialog
      v-model:open="deleteConfirmOpen"
      :title="t('viewer.delete_title')"
      :description="t('viewer.delete_body')"
      :confirm-label="t('viewer.delete_confirm')"
      :cancel-label="t('viewer.delete_cancel')"
      destructive
      @confirm="deleteThis"
    />
    <dialog ref="linkDialog" aria-labelledby="link-dialog-title" :class="dialogClass">
      <div class="space-y-3 p-5">
        <h2 id="link-dialog-title" class="font-semibold">{{ t('viewer.external_link.title') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('viewer.external_link.body') }}</p>
        <p class="rounded-sm bg-accent p-2 font-mono text-xs break-all">{{ pendingLink }}</p>
        <div class="flex justify-end gap-2">
          <Button variant="ghost" size="sm" @click="linkDialog?.close()">
            {{ t('viewer.external_link.cancel') }}
          </Button>
          <Button size="sm" @click="openPendingLink">
            {{ t('viewer.external_link.open') }}
          </Button>
        </div>
      </div>
    </dialog>
  </div>

  <p v-else class="text-muted-foreground">{{ t('viewer.loading') }}</p>
</template>
