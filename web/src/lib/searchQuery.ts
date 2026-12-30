// Mirrors parseSearch in internal/store/searchquery.go, only as far as the list
// needs it: which words to highlight in which column. The server is the one
// that filters, so anything this gets wrong only costs a highlight.

export const SEARCH_OPERATORS = [
  'from', 'to', 'cc', 'subject', 'filename', 'ext',
  'has', 'is', 'after', 'before', 'on', 'until', 'larger', 'smaller', 'category', 'with', 'by',
  'type', // the Attachments page only; the Library's server search reads it as a word
] as const
export type SearchField = (typeof SEARCH_OPERATORS)[number]

export type SearchClause = {
  field: SearchField | ''
  value: string
  phrase: boolean
  negate: boolean
  /** Where the clause sits in the raw query, as [start, end) code point offsets. */
  start: number
  end: number
}

const OPERATORS = new Set<string>(SEARCH_OPERATORS)
const ALIASES: Record<string, SearchField> = { extension: 'ext' }

export function parseSearch(raw: string): SearchClause[] {
  const out: SearchClause[] = []
  const rs = [...raw]
  const isSpace = (c: string | undefined) => c !== undefined && /\s/u.test(c)
  let i = 0
  while (i < rs.length) {
    while (i < rs.length && isSpace(rs[i])) i++
    if (i >= rs.length) break
    const c: SearchClause = { field: '', value: '', phrase: false, negate: false, start: i, end: i }
    if (rs[i] === '-' && i + 1 < rs.length && !isSpace(rs[i + 1])) {
      c.negate = true
      i++
    }
    let j = i
    while (j < rs.length && /\p{L}/u.test(rs[j])) j++
    const word = rs.slice(i, j).join('').toLowerCase()
    const key = Object.hasOwn(ALIASES, word) ? ALIASES[word]! : word
    if (j > i && rs[j] === ':' && OPERATORS.has(key)) {
      c.field = key as SearchField
      i = j + 1
    }
    if (rs[i] === '"') {
      let end = i + 1
      while (end < rs.length && rs[end] !== '"') end++
      c.value = rs.slice(i + 1, end).join('')
      c.phrase = true
      i = end + 1
    } else {
      let end = i
      while (end < rs.length && !isSpace(rs[end])) end++
      c.value = rs.slice(i, end).join('')
      i = end
    }
    c.value = c.value.trim()
    c.end = Math.min(i, rs.length)
    if (c.value) out.push(c)
  }
  return out
}

/**
 * The words to highlight in one column: the plain search words plus any
 * operator aimed at that column. Excluded words and the other operators are
 * left out, since they never appear as matched text.
 */
export function highlightTerms(raw: string, column: 'subject' | 'from'): string {
  return parseSearch(raw)
    .filter((c) => !c.negate && (c.field === '' || c.field === column) && !isMeClause(c))
    .map((c) => c.value)
    .join(' ')
}

/** The words the Attachments page highlights in file names. */
export function fileNameTerms(raw: string): string {
  return parseSearch(raw)
    .filter((c) => !c.negate && (c.field === '' || c.field === 'filename'))
    .map((c) => c.value)
    .join(' ')
}

/** The from: words, for a list whose plain words don't search the sender. */
export function senderTerms(raw: string): string {
  return parseSearch(raw)
    .filter((c) => !c.negate && c.field === 'from' && !isMeClause(c))
    .map((c) => c.value)
    .join(' ')
}

// The filter buttons beside the search box don't keep state of their own: each
// one reads and writes a clause of the query, so what the box says is always
// the whole filter, and a saved search is just its text.

const sameField = (c: SearchClause, field: SearchField) => c.field === field && !c.negate

/** Whether the query has field:value, not negated (case-insensitive). */
export function hasClause(raw: string, field: SearchField, value: string): boolean {
  const v = value.toLowerCase()
  return parseSearch(raw).some((c) => sameField(c, field) && c.value.toLowerCase() === v)
}

/** The value of the first non-negated clause for field, or ''. */
export function clauseValue(raw: string, field: SearchField): string {
  return parseSearch(raw).find((c) => sameField(c, field))?.value ?? ''
}

/** Quotes a value that has spaces, so it stays one clause. */
export function clauseToken(field: SearchField, value: string): string {
  return `${field}:${/\s/u.test(value) ? `"${value.replace(/"/g, '')}"` : value}`
}

/**
 * Removes the non-negated clauses that match, then appends tokens. Everything
 * else the person typed stays where it was.
 */
export function replaceClauses(
  raw: string,
  match: (c: SearchClause) => boolean,
  tokens: string[] = [],
): string {
  const rs = [...raw]
  const drop = parseSearch(raw).filter((c) => !c.negate && match(c))
  for (const c of [...drop].reverse()) rs.splice(c.start, c.end - c.start)
  const kept = rs.join('').replace(/\s+/gu, ' ').trim()
  return [kept, ...tokens].filter(Boolean).join(' ')
}

const DATE_FIELDS = new Set<string>(['after', 'until', 'before', 'on'])

/** The day an after: or until: clause names, or '' if it isn't a whole day. */
export function dayValue(raw: string, field: 'after' | 'until'): string {
  const v = clauseValue(raw, field)
  return /^\d{4}-\d{2}-\d{2}$/.test(v) ? v : ''
}

/** Replaces every date clause with the date picker's range. */
export function setDateClauses(raw: string, range: { from: string; to: string }): string {
  const tokens = [range.from && `after:${range.from}`, range.to && `until:${range.to}`].filter(Boolean)
  return replaceClauses(raw, (c) => DATE_FIELDS.has(c.field), tokens)
}

/** Replaces every field: clause with one for value ('' only clears). */
export function setClause(raw: string, field: SearchField, value: string): string {
  return replaceClauses(raw, (c) => c.field === field, value ? [clauseToken(field, value)] : [])
}

/** Adds field:value, or takes it out when it's already there. */
export function toggleClause(raw: string, field: SearchField, value: string): string {
  const v = value.toLowerCase()
  if (hasClause(raw, field, value)) {
    return replaceClauses(raw, (c) => c.field === field && c.value.toLowerCase() === v)
  }
  return replaceClauses(raw, () => false, [clauseToken(field, value)])
}

/** from:me, to:me, with:me: the user's own addresses, not the text "me". */
export function isMeClause(c: SearchClause): boolean {
  return !c.phrase && c.value.toLowerCase() === 'me' && (c.field === 'from' || c.field === 'to' || c.field === 'cc' || c.field === 'with')
}

export type MeFilter = '' | 'from' | 'to' | 'not_from'

/** Which "me" quick filter the query holds, if exactly one is there. */
export function meFilter(raw: string): MeFilter {
  const cs = parseSearch(raw).filter(isMeClause)
  if (cs.length !== 1) return ''
  const c = cs[0]!
  if (c.field === 'from') return c.negate ? 'not_from' : 'from'
  if (c.field === 'to' && !c.negate) return 'to'
  return ''
}

/** Replaces any me clause with the one for mode ('' clears). */
export function setMeFilter(raw: string, mode: MeFilter): string {
  const rs = [...raw]
  for (const c of parseSearch(raw).filter(isMeClause).reverse()) rs.splice(c.start, c.end - c.start)
  const kept = rs.join('').replace(/\s+/gu, ' ').trim()
  const token = { '': '', from: 'from:me', to: 'to:me', not_from: '-from:me' }[mode]
  return [kept, token].filter(Boolean).join(' ')
}

// Ray Tomlinson sent the first email between two computers in 1971; the day
// was never recorded. Keep in step with FIRST_EMAIL in DateRangePicker.vue.
export const FIRST_EMAIL_YEAR = 1971

/**
 * True when the query's dates all lie before 1971, so nothing can match: a
 * `before:` on or before 1 Jan 1971, or an `until:` / `on:` in 1970 or
 * earlier. The list uses it to explain an empty result with a small joke
 * instead of a plain "no matches".
 */
export function searchesBeforeEmail(raw: string): boolean {
  return parseSearch(raw).some((c) => {
    if (c.negate || (c.field !== 'before' && c.field !== 'until' && c.field !== 'on')) return false
    const m = /^(\d{4})(?:-(\d{1,2})(?:-(\d{1,2}))?)?$/.exec(c.value)
    if (!m) return false
    const year = Number(m[1])
    if (c.field !== 'before') return year < FIRST_EMAIL_YEAR
    const month = m[2] ? Number(m[2]) : 1
    const day = m[3] ? Number(m[3]) : 1
    return year < FIRST_EMAIL_YEAR || (year === FIRST_EMAIL_YEAR && month === 1 && day === 1)
  })
}
