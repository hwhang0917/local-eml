<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useStorage } from '@vueuse/core'
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from 'reka-ui'
import { Download, Mail, Maximize2, Minimize2, X } from '@lucide/vue'
import { api, type AttachmentItem } from '@/lib/api'
import { formatBytes, senderName } from '@/lib/format'
import { hasModifier, isTypingTarget } from '@/lib/keys'
import AttachmentPreview from '@/components/AttachmentPreview.vue'

// The attachment browser's preview: the same renderers as the email viewer's
// attachment tab, in a modal that can grow to fill the window.
const props = defineProps<{
  attachment: AttachmentItem | null
  name: string
  /** For a zip: the pos of a file inside it to open right away. */
  openEntry?: number
}>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()

// Someone who likes it big keeps it big for the next file too.
const fullscreen = useStorage('attachment-preview-fullscreen', false)

const downloadURL = computed(() =>
  props.attachment ? api.attachmentURL(props.attachment.email_sha256, props.attachment.index) : '')
const emailRoute = computed(() => props.attachment
  ? { name: 'viewer', params: { sha: props.attachment.email_sha256 }, query: { tab: 'attachments', att: String(props.attachment.index) } }
  : '')

function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'f' || hasModifier(e) || isTypingTarget(e)) return
  e.preventDefault()
  fullscreen.value = !fullscreen.value
}

const iconButton = `inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-sm text-muted-foreground
  hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring`
</script>

<!--
  Unlike ConfirmDialog this is a plain Dialog: Escape and a click on the
  backdrop both close it, since there is nothing to confirm.
  The body sets --preview-h to its own height so each renderer fills it.
-->
<template>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay
        class="fixed inset-0 z-50 bg-black/50 backdrop-blur-[2px]
          data-[state=open]:animate-in data-[state=open]:fade-in-0
          data-[state=closed]:animate-out data-[state=closed]:fade-out-0"
      />
      <DialogContent
        v-if="attachment"
        class="fixed z-50 flex flex-col overflow-hidden border border-hairline bg-background shadow-xl outline-none
          data-[state=open]:animate-in data-[state=open]:fade-in-0
          data-[state=closed]:animate-out data-[state=closed]:fade-out-0"
        :class="fullscreen
          ? 'inset-0 [--preview-h:calc(100dvh-5.5rem)]'
          : 'left-1/2 top-1/2 h-[85dvh] w-[min(72rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 rounded-xl [--preview-h:calc(85dvh-5.5rem)]'"
        @keydown="onKeydown"
      >
        <header class="flex h-14 shrink-0 items-center gap-2 border-b px-4">
          <div class="min-w-0 flex-1">
            <DialogTitle class="truncate text-sm font-semibold" :title="name">{{ name }}</DialogTitle>
            <DialogDescription class="truncate text-xs text-muted-foreground">
              {{ formatBytes(attachment.size) }} · {{ senderName(attachment.email_from) }}
            </DialogDescription>
          </div>
          <button
            type="button"
            :class="iconButton"
            :title="fullscreen ? t('attachments.preview.exit_fullscreen') : t('attachments.preview.fullscreen')"
            :aria-label="fullscreen ? t('attachments.preview.exit_fullscreen') : t('attachments.preview.fullscreen')"
            :aria-pressed="fullscreen"
            @click="fullscreen = !fullscreen"
          >
            <Minimize2 v-if="fullscreen" class="h-4 w-4" />
            <Maximize2 v-else class="h-4 w-4" />
          </button>
          <a
            :href="downloadURL"
            :class="iconButton"
            :title="t('viewer.download')"
            :aria-label="t('attachments.download_named', { name })"
          >
            <Download class="h-4 w-4" />
          </a>
          <RouterLink
            :to="emailRoute"
            :class="iconButton"
            :title="t('attachments.go_to_email')"
            :aria-label="t('attachments.go_to_email')"
            @click="open = false"
          >
            <Mail class="h-4 w-4" />
          </RouterLink>
          <DialogClose :class="iconButton" :title="t('attachments.preview.close')" :aria-label="t('attachments.preview.close')">
            <X class="h-4 w-4" />
          </DialogClose>
        </header>
        <div class="min-h-0 flex-1 overflow-auto p-4">
          <AttachmentPreview :key="`${attachment.email_sha256}/${attachment.index}`" :sha="attachment.email_sha256" :attachment="attachment" :open-entry="openEntry" standalone />
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
