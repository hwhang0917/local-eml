// Mirrors internal/store/chosung.go and fold.go so the list highlights exactly
// what the server matched. Two modes, chosen per word the same way the server
// does: a word holding compatibility jamo is a 초성검색 and folds Hangul
// syllables to their initial consonant; anything else is plain text and folds
// case and accents only, because folding syllables there would highlight 하고
// for the query 한국.
const CHOSUNG = [
  'ㄱ', 'ㄲ', 'ㄴ', 'ㄷ', 'ㄸ', 'ㄹ', 'ㅁ', 'ㅂ', 'ㅃ', 'ㅅ',
  'ㅆ', 'ㅇ', 'ㅈ', 'ㅉ', 'ㅊ', 'ㅋ', 'ㅌ', 'ㅍ', 'ㅎ',
]

const HANGUL_BASE = 0xac00
const HANGUL_LAST = 0xd7a3
const JAMO_PER_CHOSUNG = 21 * 28

function hasJamo(s: string): boolean {
  for (const c of s) {
    const cp = c.codePointAt(0)!
    if (cp >= 0x3131 && cp <= 0x318e) return true
  }
  return false
}

// Mirrors fold in internal/store/fold.go: letters that fold to other letters
// rather than by dropping a mark, and letters that only look like a letter
// plus a mark (й is not и, мой is not мои).
const FOLD_LETTERS: Record<string, string> = {
  'ß': 'ss', 'ł': 'l', 'ø': 'o', 'æ': 'ae', 'œ': 'oe', 'ı': 'i',
  'đ': 'd', 'ð': 'd', 'þ': 'th', 'ħ': 'h', 'ŀ': 'l', 'ſ': 's',
  'ς': 'σ',
}
const FOLD_KEEP = new Set(['й', 'ў', 'ї'])
const FOLD_SCRIPT = /[\p{Script=Latin}\p{Script=Greek}\p{Script=Cyrillic}]/u
const MARK = /\p{Mn}/gu

// Folds one character for matching: lower case, and for Latin, Greek and
// Cyrillic letters no accents (Straße → strasse, Καλημέρα → καλημερα, ёлка →
// елка), as the server's search does. In 초성 mode a Hangul syllable becomes
// its initial consonant. The result can be longer than one character (ß →
// ss); findRanges maps matches back to the original characters.
function foldChar(c: string, chosung: boolean): string {
  const cp = c.codePointAt(0)!
  if (chosung && cp >= HANGUL_BASE && cp <= HANGUL_LAST) {
    return CHOSUNG[Math.floor((cp - HANGUL_BASE) / JAMO_PER_CHOSUNG)]
  }
  const lower = c.toLowerCase()
  if (FOLD_LETTERS[lower]) return FOLD_LETTERS[lower]
  if (cp < 0x80 || FOLD_KEEP.has(lower) || !FOLD_SCRIPT.test(c)) return lower
  return [...lower.normalize('NFD').replace(MARK, '')].map((d) => FOLD_LETTERS[d] ?? d).join('')
}

export type Segment = { text: string; match: boolean }

// Matching runs over the folded characters of the text, each tagged with the
// original character it came from, so a match maps back to whole original
// characters even when folding changed the length (ß → ss, İ → i). Arrays
// rather than joined strings keep astral characters (emoji) in step too.
type Folded = { chars: string[]; from: number[] }

function foldText(chars: string[], chosung: boolean): Folded {
  const out: Folded = { chars: [], from: [] }
  chars.forEach((c, i) => {
    for (const f of foldChar(c, chosung)) {
      out.chars.push(f)
      out.from.push(i)
    }
  })
  return out
}

function findRanges(haystack: Folded, needle: string[]): Array<[number, number]> {
  const found: Array<[number, number]> = []
  const hay = haystack.chars
  if (needle.length === 0 || needle.length > hay.length) return found
  outer: for (let i = 0; i <= hay.length - needle.length; i++) {
    for (let j = 0; j < needle.length; j++) {
      if (hay[i + j] !== needle[j]) continue outer
    }
    found.push([haystack.from[i], haystack.from[i + needle.length - 1] + 1])
  }
  return found
}

function mergeRanges(ranges: Array<[number, number]>): Array<[number, number]> {
  if (ranges.length === 0) return ranges
  const sorted = [...ranges].sort((a, b) => a[0] - b[0])
  const merged: Array<[number, number]> = [sorted[0]]
  for (const [start, end] of sorted.slice(1)) {
    const last = merged[merged.length - 1]
    if (start <= last[1]) last[1] = Math.max(last[1], end)
    else merged.push([start, end])
  }
  return merged
}

/**
 * Splits text into alternating plain and matching segments for the query.
 * Every term must be highlighted independently — the server ANDs them, so a
 * row can match on terms that appear in any order.
 */
export function highlightSegments(text: string, query: string): Segment[] {
  const trimmed = query.trim()
  if (!text || !trimmed) return text ? [{ text, match: false }] : []

  const chars = [...text]
  // The mode is chosen per term, as the server does, so 'ㅎㄱ invoice' is a
  // 초성 match for the first word and a plain match for the second.
  const foldedPlain = foldText(chars, false)
  let foldedChosung: Folded | null = null

  const ranges: Array<[number, number]> = []
  for (const term of trimmed.split(/\s+/)) {
    const chosung = hasJamo(term)
    if (chosung) foldedChosung ??= foldText(chars, true)
    const foldedTerm = foldText([...term], chosung).chars
    ranges.push(...findRanges(chosung ? foldedChosung! : foldedPlain, foldedTerm))
  }

  const merged = mergeRanges(ranges)
  if (merged.length === 0) return [{ text, match: false }]

  const segments: Segment[] = []
  let cursor = 0
  for (const [start, end] of merged) {
    if (start > cursor) segments.push({ text: chars.slice(cursor, start).join(''), match: false })
    segments.push({ text: chars.slice(start, end).join(''), match: true })
    cursor = end
  }
  if (cursor < chars.length) segments.push({ text: chars.slice(cursor).join(''), match: false })
  return segments
}
