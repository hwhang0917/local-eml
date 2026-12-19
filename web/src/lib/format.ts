import { useStorage } from '@vueuse/core'
import { i18n } from '@/i18n'
import type { Email, PartInfo, RiskReason } from '@/lib/api'

export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MB`
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

export type DateFormat = 'absolute' | 'relative'
export const dateFormat = useStorage<DateFormat>('settings-date-format', 'absolute')

/** First day of the week in the date-range calendar: 0 = Sunday, 1 = Monday. */
export type WeekStart = 0 | 1
export const weekStartsOn = useStorage<WeekStart>('settings-week-start', 0)
/** Show the phishing-heuristics warning banner and library icon. */
export const riskWarnings = useStorage('settings-risk-warnings', true)

// Heuristic findings are shown until the user flags the message either way
// (the flag banner takes over, or "safe" vetoes it) or turns warnings off.
export function riskFor(email: Email): RiskReason[] {
  return riskWarnings.value && !email.flag ? email.risk ?? [] : []
}

// Building an Intl formatter is far slower than using one, and toLocaleString
// builds a new one on every call. A list page formats a date per row, so keep
// one formatter per locale and option set.
const dateFormatters = new Map<string, Intl.DateTimeFormat>()
function dateFormatter(locale: string, opts: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const key = locale + JSON.stringify(opts)
  let f = dateFormatters.get(key)
  if (!f) {
    f = new Intl.DateTimeFormat(locale, opts)
    dateFormatters.set(key, f)
  }
  return f
}
const relativeFormatters = new Map<string, Intl.RelativeTimeFormat>()
function relativeFormatter(locale: string): Intl.RelativeTimeFormat {
  let f = relativeFormatters.get(locale)
  if (!f) {
    f = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
    relativeFormatters.set(locale, f)
  }
  return f
}

export function formatDate(iso: string | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (isNaN(d.getTime()) || d.getFullYear() < 2) return ''
  if (dateFormat.value === 'relative') return formatRelative(d, i18n.global.locale.value)
  return absoluteShort(d)
}

/** The date without the time, for a list column in a narrow window. The
 *  relative form is already short, so it stays as it is. */
export function formatDateCompact(iso: string | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (isNaN(d.getTime()) || d.getFullYear() < 2) return ''
  if (dateFormat.value === 'relative') return formatRelative(d, i18n.global.locale.value)
  return dateFormatter(i18n.global.locale.value, COMPACT).format(d)
}

const COMPACT: Intl.DateTimeFormatOptions = { year: 'numeric', month: 'short', day: 'numeric' }

const ABSOLUTE_LONG: Intl.DateTimeFormatOptions = {
  year: 'numeric',
  month: 'long',
  day: 'numeric',
  weekday: 'short',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  timeZoneName: 'short',
}

export function formatDateAbsolute(iso: string | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (isNaN(d.getTime()) || d.getFullYear() < 2) return ''
  return dateFormatter(i18n.global.locale.value, ABSOLUTE_LONG).format(d)
}

/** Unix seconds as an ISO string; '' for 0 (no date), so formatters show nothing. */
export function isoFromSeconds(secs: number): string {
  return secs > 0 ? new Date(secs * 1000).toISOString() : ''
}

/** Unix seconds (the IMAP profile's last_synced_at) in the long absolute form. */
export function formatEpoch(ts: number): string {
  return dateFormatter(i18n.global.locale.value, ABSOLUTE_LONG).format(new Date(ts * 1000))
}

const ABSOLUTE_SHORT: Intl.DateTimeFormatOptions = {
  year: 'numeric',
  month: 'short',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
}

function absoluteShort(d: Date): string {
  return dateFormatter(i18n.global.locale.value, ABSOLUTE_SHORT).format(d)
}

function formatRelative(d: Date, locale: string): string {
  const rtf = relativeFormatter(locale)
  const diffSec = Math.round((d.getTime() - Date.now()) / 1000)
  const abs = Math.abs(diffSec)
  if (abs < 60) return rtf.format(diffSec, 'second')
  const min = Math.round(diffSec / 60)
  if (Math.abs(min) < 60) return rtf.format(min, 'minute')
  const hr = Math.round(min / 60)
  if (Math.abs(hr) < 24) return rtf.format(hr, 'hour')
  const day = Math.round(hr / 24)
  if (Math.abs(day) < 7) return rtf.format(day, 'day')
  const week = Math.round(day / 7)
  if (Math.abs(week) < 5) return rtf.format(week, 'week')
  const month = Math.round(day / 30)
  if (Math.abs(month) < 12) return rtf.format(month, 'month')
  const year = Math.round(day / 365)
  return rtf.format(year, 'year')
}

export function shortSHA(s: string): string {
  return s.slice(0, 8)
}

/** Attachments without a filename are named by their part index. */
export function attachmentName(a: PartInfo): string {
  return a.filename || i18n.global.t('viewer.attachment_fallback', { index: a.index })
}

const SENDER_MAX_CHARS = 10

// The sender's whole display name, unshortened, for places with room for it
// (or that truncate it with CSS and show the rest on hover).
export function senderFullName(addr: string | undefined): string {
  if (!addr) return ''
  const m = /^\s*"?([^"<]*?)"?\s*<([^>]*)>/.exec(addr)
  return (m && (m[1].trim() || m[2])) || addr.trim().replace(/^<|>$/g, '')
}

export function senderName(addr: string | undefined): string {
  if (!addr) return ''
  const trimmed = addr.trim()
  const angle = trimmed.indexOf('<')
  let name = ''
  if (angle > 0) {
    name = trimmed.slice(0, angle).trim().replace(/^"(.*)"$/, '$1').trim()
  }
  if (!name) {
    const bareEmail = trimmed.replace(/^<|>$/g, '')
    const at = bareEmail.indexOf('@')
    name = at > 0 ? bareEmail.slice(0, at) : bareEmail
  }
  const chars = Array.from(name)
  if (chars.length > SENDER_MAX_CHARS) {
    return chars.slice(0, SENDER_MAX_CHARS).join('') + '…'
  }
  return name
}
