// The in-page check behind the layout tests. It runs inside the browser (it is
// passed to page.evaluate), so it must not reference anything outside itself.
//
// It reports three kinds of problem:
//  - "mid-word": a line wraps inside a word, like the Korean button label that
//    once rendered as "다운로" / "드". Japanese and Chinese may break between
//    kanji and kana anywhere (that is normal typography there), so words with
//    those are left alone; Latin, digit and Hangul runs always count.
//    Katakana words count in headings and short labels (30 characters or
//    less): Japanese paragraphs commonly break inside a katakana word, a
//    title or a button should not.
//    Code and preformatted text (commands, URLs, email bodies) is skipped.
//  - "wrapped": a control (button, tab, menu item, badge, table header, nav
//    link) whose label takes more than one line at all. Labels that wrap make
//    toolbars ragged even when the break is between words. Separate pieces
//    of text on their own lines (a title and a description) are fine; one
//    piece of text running onto a second line is not.
//  - "overflow": the page scrolls sideways, so text ran out of the window.
//
// Text that may legitimately wrap anywhere (user data such as long subjects
// or file names) can opt out with a data-wrap-ok attribute on any ancestor.

export type Problem = {
  kind: 'mid-word' | 'wrapped' | 'overflow'
  where: string
  text: string
}

export function findBadBreaks(): Problem[] {
  const problems: Problem[] = []
  const lang = document.documentElement.lang || 'en'
  const segmenter = new Intl.Segmenter(lang, { granularity: 'word' })

  const CONTROLS = [
    'button',
    '[role=button]',
    '[role=tab]',
    '[role=menuitem]',
    '[role=menuitemradio]',
    '[role=menuitemcheckbox]',
    '[role=option]',
    'th',
    '[data-slot=badge]',
    'nav a',
  ].join(',')
  const OPT_OUT = '[data-wrap-ok]'
  const NO_WORD_CHECK = 'pre, code, kbd, samp'

  // Letters that never take a line break between them inside one word.
  const tight = /[\p{Script=Hangul}\p{Script=Latin}\p{Nd}]/u
  // Words with kanji or hiragana may break between any two characters.
  const cjkFree = /[\p{Script=Han}\p{Script=Hiragana}]/u
  const katakana = /\p{Script=Katakana}/u

  function describe(el: Element): string {
    const parts: string[] = []
    let e: Element | null = el
    for (let i = 0; e && i < 4 && e !== document.body; i++, e = e.parentElement) {
      let s = e.tagName.toLowerCase()
      const testid = e.getAttribute('data-testid') || e.getAttribute('data-tour')
      if (testid) s += `[${testid}]`
      else if (e.getAttribute('role')) s += `[role=${e.getAttribute('role')}]`
      parts.unshift(s)
    }
    return parts.join(' > ')
  }

  // Screen-reader-only text (sr-only: a 1px clipped box) is not seen.
  function visible(el: Element): boolean {
    if (!el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) return false
    const r = el.getBoundingClientRect()
    return r.width > 1 && r.height > 1
  }

  // The line each character sits on, as its rect's vertical centre; null for
  // whitespace and characters that are not laid out.
  function charLines(node: Text): (number | null)[] {
    const s = node.data
    const out: (number | null)[] = new Array(s.length).fill(null)
    const range = document.createRange()
    for (let i = 0; i < s.length; i++) {
      if (/\s/.test(s[i])) continue
      const end = i + (s.codePointAt(i)! > 0xffff ? 2 : 1)
      range.setStart(node, i)
      range.setEnd(node, end)
      const rects = range.getClientRects()
      if (rects.length === 1 && rects[0].width > 0) out[i] = rects[0].top + rects[0].height / 2
      i = end - 1
    }
    return out
  }

  function sameLine(a: number, b: number, el: Element): boolean {
    const lh = parseFloat(getComputedStyle(el).fontSize) || 16
    return Math.abs(a - b) < lh * 0.6
  }

  function show(s: string, at: number): string {
    return (s.slice(0, at) + '|' + s.slice(at)).replace(/\s+/g, ' ').trim()
  }

  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
  const seen = new Set<string>()
  for (let n = walker.nextNode() as Text | null; n; n = walker.nextNode() as Text | null) {
    const el = n.parentElement
    if (!el || !n.data.trim()) continue
    if (el.closest(OPT_OUT) || el.closest(NO_WORD_CHECK) || el.closest('script,style,noscript,svg')) continue
    if (!visible(el)) continue
    const lines = charLines(n)
    const s = n.data
    const reportAt = (at: number) => {
      const key = `${describe(el)}|${s}`
      if (seen.has(key)) return
      seen.add(key)
      problems.push({ kind: 'mid-word', where: describe(el), text: show(s, at) })
    }
    // Neighbouring characters (no whitespace between) on different lines.
    let prev = -1
    for (let i = 0; i < s.length; i++) {
      const y = lines[i]
      if (y === null) {
        if (/\s/.test(s[i])) prev = -1
        continue
      }
      if (prev >= 0 && !sameLine(lines[prev]!, y, el)) {
        const a = s[prev]
        const b = s[i]
        if (tight.test(a) && tight.test(b)) reportAt(i)
      }
      prev = i
    }
    // Breaks inside a word, by the browser's own word segmentation.
    for (const seg of segmenter.segment(s)) {
      if (!seg.isWordLike || seg.segment.length < 2) continue
      if (cjkFree.test(seg.segment)) continue
      if (katakana.test(seg.segment) && s.trim().length > 30 && !el.closest('h1,h2,h3,h4,h5,h6')) continue
      let first: number | null = null
      for (let i = seg.index; i < seg.index + seg.segment.length; i++) {
        const y = lines[i]
        if (y === null) continue
        if (first === null) first = y
        else if (!sameLine(first, y, el)) {
          reportAt(i)
          break
        }
      }
    }
  }

  for (const el of document.querySelectorAll(CONTROLS)) {
    if (el.closest(OPT_OUT) || !visible(el)) continue
    const texts = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
    for (let t = texts.nextNode() as Text | null; t; t = texts.nextNode() as Text | null) {
      const parent = t.parentElement
      if (!parent || !t.data.trim() || parent.closest(OPT_OUT) || !visible(parent)) continue
      const ys = charLines(t).filter((y): y is number => y !== null)
      if (ys.some((y) => !sameLine(ys[0], y, parent))) {
        problems.push({ kind: 'wrapped', where: describe(el), text: el.textContent!.replace(/\s+/g, ' ').trim() })
        break
      }
    }
  }

  const doc = document.documentElement
  if (doc.scrollWidth > doc.clientWidth + 1) {
    problems.push({ kind: 'overflow', where: 'page', text: `${doc.scrollWidth}px wide in a ${doc.clientWidth}px window` })
  }
  return problems
}
