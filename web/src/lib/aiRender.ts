// Markdown from the local model, made safe to show in the app itself (not in
// a sandboxed frame like attachments). The model reads mail written by
// strangers, so its output is untrusted: no images (a remote one would leak
// that the mail was read, and Offline mode promises no requests), no
// styles, and links only to messages in this archive.
import DOMPurify from 'dompurify'
import { Marked } from 'marked'
import { APP_BASE } from '@/lib/base'

const marked = new Marked({ gfm: true, breaks: true })

const EMAIL_LINK = /^\/?email\/([0-9a-f]{64})$/

/** The message id a link from the model points at, or null. */
export function emailLinkId(href: string): string | null {
  return EMAIL_LINK.exec(href.trim())?.[1] ?? null
}

export function renderAnswer(source: string): string {
  const raw = marked.parse(source, { async: false })
  const frag = DOMPurify.sanitize(raw, {
    RETURN_DOM_FRAGMENT: true,
    ALLOWED_TAGS: ['p', 'br', 'strong', 'em', 'b', 'i', 'del', 'code', 'pre', 'blockquote', 'ul', 'ol', 'li',
      'a', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'table', 'thead', 'tbody', 'tr', 'th', 'td', 'hr'],
    ALLOWED_ATTR: ['href'],
  })
  for (const a of frag.querySelectorAll('a')) {
    const id = emailLinkId(a.getAttribute('href') ?? '')
    if (id) {
      a.setAttribute('href', `${APP_BASE}email/${id}`)
      a.dataset.email = id
    } else {
      // Any other link: keep the words, drop the link.
      a.replaceWith(...a.childNodes)
    }
  }
  const div = document.createElement('div')
  div.append(frag)
  return div.innerHTML
}
