import type { RouteLocationRaw } from 'vue-router'

// Mirrors splitFrom/messageAddrs in internal/store/contacts.go closely enough
// to turn a header the list shows into the address its contact page is keyed
// by. The server lower-cases addresses, so this does too.

/** The address in one header value ("Ann <ann@x.com>", "ann@x.com"), or ''. */
export function addressOf(header: string | undefined): string {
  if (!header) return ''
  const h = header.trim()
  const lt = h.lastIndexOf('<')
  if (lt >= 0) {
    const gt = h.indexOf('>', lt)
    if (gt > lt) return clean(h.slice(lt + 1, gt))
  }
  return clean(h)
}

function clean(addr: string): string {
  const a = addr.trim().replace(/^mailto:/i, '').toLowerCase()
  return /^[^\s@<>",;]+@[^\s@<>",;]+$/.test(a) ? a : ''
}

/** The name part of a header, without quotes; '' when there is none. */
export function nameOf(header: string | undefined): string {
  if (!header) return ''
  const h = header.trim()
  const lt = h.lastIndexOf('<')
  if (lt <= 0) return ''
  return h.slice(0, lt).trim().replace(/^"(.*)"$/, '$1').trim()
}

/**
 * A To or Cc list as stored: the header split on every comma, which also
 * splits a quoted "Doe, Jane" name. Pieces are glued back until a quote
 * closes, so each entry is one recipient again.
 */
export function joinRecipients(parts: string[]): string[] {
  const out: string[] = []
  let buf = ''
  for (const p of parts) {
    buf = buf ? `${buf}, ${p}` : p
    if ((buf.match(/"/g)?.length ?? 0) % 2 === 0) {
      out.push(buf)
      buf = ''
    }
  }
  if (buf) out.push(buf)
  return out
}

export function contactRoute(address: string): RouteLocationRaw {
  return { name: 'contact', query: { address } }
}

/** A stable hue for a contact's initial badge, so a person keeps their colour. */
export function contactHue(address: string): number {
  let h = 0
  for (let i = 0; i < address.length; i++) h = (h * 31 + address.charCodeAt(i)) >>> 0
  return h % 360
}

/** One or two letters for the badge: the name's initial(s), else the address's. */
export function initials(name: string, address: string): string {
  const src = (name || address).trim()
  const words = src.split(/[\s.@_-]+/).filter(Boolean)
  // Hangul and kana names read best as their first character alone.
  if (words.length === 0) return '?'
  const first = [...words[0]!][0] ?? '?'
  if (!name || /[^\u0000-ɏ]/.test(first) || words.length < 2) return first.toUpperCase()
  return (first + ([...words[1]!][0] ?? '')).toUpperCase()
}
