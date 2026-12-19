import { File, FileArchive, FileImage, FilePlay, FileSpreadsheet, FileText, FileType } from '@lucide/vue'
import type { AttachmentKind } from '@/lib/api'

/** The icon each attachment kind is drawn with in file lists. */
export const KIND_ICONS: Record<AttachmentKind, unknown> = {
  image: FileImage,
  pdf: FileType,
  document: FileText,
  spreadsheet: FileSpreadsheet,
  archive: FileArchive,
  media: FilePlay,
  other: File,
}
