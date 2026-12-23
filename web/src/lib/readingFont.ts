import { useStorage } from '@vueuse/core'
import { watchEffect } from 'vue'

/**
 * Reading aids for Settings → Accessibility → Text.
 *
 * Font: the Latin typeface. Atkinson Hyperlegible (Braille Institute) keeps
 * look-alike letters apart (I l 1, O 0, b d); OpenDyslexic gives letters
 * heavier bottoms so they don't seem to flip. Both cover Latin only, so
 * Korean, Japanese and Chinese keep Pretendard / Noto Sans. Each font's CSS
 * is a separate chunk, loaded only once someone picks it.
 *
 * Spacing: "wide" adds letter, word and line spacing (close to the WCAG
 * 1.4.12 text-spacing values), which research backs more than letter shapes.
 *
 * Both hang off data attributes on <html> (see style.css), applied from
 * main.ts before mount like theme and text size.
 */
export type ReadingFont = 'default' | 'atkinson' | 'opendyslexic'
export type ReadingSpacing = 'normal' | 'wide'

export const READING_FONTS: readonly ReadingFont[] = ['default', 'atkinson', 'opendyslexic']
export const READING_SPACINGS: readonly ReadingSpacing[] = ['normal', 'wide']

export const readingFont = useStorage<ReadingFont>('settings-font', 'default')
export const readingSpacing = useStorage<ReadingSpacing>('settings-spacing', 'normal')

/** The CSS font-family name each choice loads, for HTML emails too. */
export const FONT_FAMILY: Record<Exclude<ReadingFont, 'default'>, string> = {
  atkinson: 'Atkinson Hyperlegible Next Variable',
  opendyslexic: 'OpenDyslexic',
}

const loaders: Record<Exclude<ReadingFont, 'default'>, () => Promise<unknown>> = {
  atkinson: () => import('@fontsource-variable/atkinson-hyperlegible-next/wght.css'),
  opendyslexic: () => Promise.all([
    import('@fontsource/opendyslexic/latin-400.css'),
    import('@fontsource/opendyslexic/latin-700.css'),
  ]),
}

/** Loads a font's CSS (Settings shows each option in its own face). */
export function loadReadingFont(f: Exclude<ReadingFont, 'default'>): Promise<unknown> {
  return loaders[f]().catch(() => {})
}

function knownFont(f: string): f is ReadingFont {
  return (READING_FONTS as readonly string[]).includes(f)
}

export function applyReadingAids() {
  watchEffect(() => {
    const root = document.documentElement
    const font = knownFont(readingFont.value) ? readingFont.value : 'default'
    if (font === 'default') {
      delete root.dataset.font
    } else {
      // A font that fails to load only costs the typeface: the stack falls
      // back to Roboto.
      void loadReadingFont(font)
      root.dataset.font = font
    }
    if (readingSpacing.value === 'wide') root.dataset.spacing = 'wide'
    else delete root.dataset.spacing
  })
}

/**
 * CSS for an HTML email's own document, so the reading aids reach it too.
 * The frame can't see the app's @font-face rules, so the chosen font's rules
 * are copied in from the app's stylesheets (the email CSP allows fonts from
 * the app's /assets/). '' when both aids are off: emails then look as sent.
 */
export function emailReadingCSS(): string {
  const font = knownFont(readingFont.value) ? readingFont.value : 'default'
  const wide = readingSpacing.value === 'wide'
  if (font === 'default' && !wide) return ''
  const parts: string[] = []
  if (font !== 'default') {
    const family = FONT_FAMILY[font]
    for (const sheet of Array.from(document.styleSheets)) {
      let rules: CSSRuleList
      try {
        rules = sheet.cssRules
      } catch {
        continue
      }
      for (const r of Array.from(rules)) {
        if (r instanceof CSSFontFaceRule && r.style.getPropertyValue('font-family').replace(/['"]/g, '') === family) {
          parts.push(r.cssText)
        }
      }
    }
    // Generic families only follow: CJK text falls through to the email's
    // or the system's own fonts.
    parts.push(`body, body * { font-family: '${family}', sans-serif !important; }`)
  }
  if (wide) {
    parts.push('body, body * { letter-spacing: 0.05em !important; word-spacing: 0.12em !important; }')
    parts.push('body p, body li, body td, body div, body span { line-height: 1.7 !important; }')
  }
  return parts.join('\n')
}
