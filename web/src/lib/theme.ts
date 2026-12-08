import { useStorage, usePreferredDark } from '@vueuse/core'
import { computed, watchEffect } from 'vue'

/**
 * Color theme. "system" follows the OS setting and changes live when it does;
 * "light" and "dark" pin it. Dark styles hang off a `dark` class on <html>
 * (see the @custom-variant in style.css), and color-scheme is set to match so
 * native scrollbars and form controls agree with the page, not the OS.
 */
export type Theme = 'system' | 'light' | 'dark'

export const THEMES: readonly Theme[] = ['system', 'light', 'dark']

export const theme = useStorage<Theme>('settings-theme', 'system')

const prefersDark = usePreferredDark()

export const isDark = computed(() =>
  theme.value === 'dark' || (theme.value !== 'light' && prefersDark.value),
)

/**
 * Applies the theme to <html> and keeps it in sync. Called from main.ts before
 * the app mounts, like applyTextSize, so the first paint is already in the
 * right colors (CSP blocks an inline script in <head>).
 */
export function applyTheme() {
  watchEffect(() => {
    const root = document.documentElement
    root.classList.toggle('dark', isDark.value)
    root.style.colorScheme = isDark.value ? 'dark' : 'light'
  })
}
