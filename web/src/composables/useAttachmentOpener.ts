import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { api, type AttachmentItem } from '@/lib/api'
import { previewKind } from '@/lib/attachmentPreview'
import { startDownload } from '@/lib/download'

/**
 * Opening a file from a list: a file we can render opens in the preview
 * dialog, anything else asks before downloading. Bind previewing/previewOpen
 * to AttachmentPreviewDialog and confirming/confirmOpen to the download
 * ConfirmDialog.
 */
export function useAttachmentOpener() {
  const { t } = useI18n()
  const previewing = ref<AttachmentItem | null>(null)
  const previewOpen = ref(false)
  // For a zip: the file inside it to open right away.
  const previewEntry = ref<number>()
  const confirming = ref<AttachmentItem | null>(null)
  const confirmOpen = ref(false)

  function open(a: AttachmentItem, entry?: number) {
    if (previewKind(a)) {
      previewEntry.value = entry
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

  return { previewing, previewOpen, previewEntry, confirming, confirmOpen, open, download }
}
