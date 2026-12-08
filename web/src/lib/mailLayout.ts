import { useStorage } from '@vueuse/core'

/**
 * How the Library shows mail (Settings > Appearance). "classic" is the one
 * list with a separate page per email, as before; "folders" is three columns:
 * accounts and folders, the folder's mail, and the open email. Saved in this
 * browser, like the text size. Classic stays the default.
 */
export type MailLayout = 'classic' | 'folders'

export const MAIL_LAYOUTS: readonly MailLayout[] = ['classic', 'folders']

export const mailLayout = useStorage<MailLayout>('settings-mail-layout', 'classic')
