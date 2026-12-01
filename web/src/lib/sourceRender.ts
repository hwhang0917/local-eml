// The heavy half of code and Markdown previews: highlight.js, marked and
// DOMPurify. Imported only when a preview opens (see CodePreview.vue).
import hljs from 'highlight.js/lib/common'
import dart from 'highlight.js/lib/languages/dart'
import dockerfile from 'highlight.js/lib/languages/dockerfile'
import dos from 'highlight.js/lib/languages/dos'
import powershell from 'highlight.js/lib/languages/powershell'
import properties from 'highlight.js/lib/languages/properties'
import scala from 'highlight.js/lib/languages/scala'
import DOMPurify from 'dompurify'
import { Marked } from 'marked'

hljs.registerLanguage('dart', dart)
hljs.registerLanguage('dockerfile', dockerfile)
hljs.registerLanguage('dos', dos)
hljs.registerLanguage('powershell', powershell)
hljs.registerLanguage('properties', properties)
hljs.registerLanguage('scala', scala)

function escapeHTML(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

/** HTML for text, with highlight.js token spans. Text is always escaped. */
export function highlight(text: string, language: string): string {
  if (language === 'plaintext' || !hljs.getLanguage(language)) return escapeHTML(text)
  return hljs.highlight(text, { language, ignoreIllegals: true }).value
}

const marked = new Marked({
  gfm: true,
  // Fenced code blocks get the same highlighting as code attachments.
  renderer: {
    code({ text, lang }) {
      const language = (lang ?? '').trim().split(/\s+/)[0].toLowerCase()
      const html = language && hljs.getLanguage(language) ? highlight(text, language) : escapeHTML(text)
      return `<pre><code class="hljs">${html}</code></pre>\n`
    },
  },
})

/**
 * Markdown to sanitized HTML. Remote images become a text placeholder (the
 * frame's CSP would block them anyway, and a broken-image icon tells the
 * reader less); data: images stay. Links keep their href so the viewer can
 * hand them to its "open external link?" dialog.
 */
export function renderMarkdown(source: string, imagePlaceholder: (alt: string) => string): string {
  const raw = marked.parse(source, { async: false })
  const frag = DOMPurify.sanitize(raw, {
    RETURN_DOM_FRAGMENT: true,
    FORBID_TAGS: ['style', 'form', 'button', 'textarea', 'select', 'iframe', 'object', 'embed', 'video', 'audio', 'source', 'picture'],
    FORBID_ATTR: ['style', 'srcset'],
  })
  for (const img of frag.querySelectorAll('img')) {
    const src = img.getAttribute('src') ?? ''
    if (src.startsWith('data:image/') && !src.startsWith('data:image/svg')) continue
    const span = document.createElement('span')
    span.className = 'blocked-image'
    span.textContent = imagePlaceholder(img.getAttribute('alt') ?? '')
    img.replaceWith(span)
  }
  const div = document.createElement('div')
  div.append(frag)
  return div.innerHTML
}

/** The language's display name, like "Python", or null for plain text. */
export function languageName(language: string): string | null {
  if (language === 'plaintext') return null
  return hljs.getLanguage(language)?.name ?? null
}
