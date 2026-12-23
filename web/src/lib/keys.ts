import { ref } from 'vue'
import { useStorage } from '@vueuse/core'

/**
 * True when a keydown should be left alone: the user is typing in a field or
 * mid-IME-composition (essential for Korean input, where every keystroke
 * composes). Escape is the caller's business — it is often meaningful even
 * inside an input.
 */
export function isTypingTarget(e: KeyboardEvent): boolean {
  if (e.isComposing) return true
  const el = e.target as HTMLElement | null
  if (!el) return false
  return (
    el.tagName === 'INPUT' ||
    el.tagName === 'TEXTAREA' ||
    el.tagName === 'SELECT' ||
    el.isContentEditable
  )
}

/** True when a modifier is held, so plain-letter shortcuts don't shadow browser ones. */
export function hasModifier(e: KeyboardEvent): boolean {
  return e.ctrlKey || e.metaKey || e.altKey
}

/**
 * Settings → Accessibility → Single-key shortcuts. Speech input types what it hears,
 * and a shaky hand hits keys by accident, so shortcuts made of one character
 * can be turned off (WCAG 2.1.4). Arrows, Enter, Esc and Ctrl/Cmd shortcuts
 * are not affected.
 */
export const singleKeyShortcuts = useStorage('settings-single-key-shortcuts', true)

/** True when the key types a character: a letter, digit or symbol, with or without Shift. */
function isCharacterKey(e: KeyboardEvent): boolean {
  return e.key.length === 1
}

/** The check every shortcut without Ctrl/Cmd/Alt starts with: true when the key isn't ours to act on. */
export function ignoreShortcut(e: KeyboardEvent): boolean {
  return hasModifier(e) || isTypingTarget(e) || (!singleKeyShortcuts.value && isCharacterKey(e))
}

/** " (F)" to put after a button's tooltip, or nothing while single-key shortcuts are off. */
export function keyHint(key: string): string {
  return singleKeyShortcuts.value ? ` (${key})` : ''
}

/** Opens the shortcut list (ShortcutsHelp), which `?` can't do while single-key shortcuts are off. */
export const shortcutsHelpOpen = ref(false)
