import { computed } from 'vue'
import { breakpointsTailwind, useWindowSize } from '@vueuse/core'
import { textScale } from '@/lib/textSize'

// The window widths the tables drop columns at, on Tailwind's breakpoints so
// they line up with the md:/lg:/xl: classes around them at the original text
// size (S). Any desktop window width works: below sm the header folds its
// pages into a menu and the lists stack their columns (phones are kept out
// by device in lib/mobile.ts, not by width).
//
// Columns are sized in rem, so with larger text (Settings > Accessibility) they
// need proportionally more room: each width scales with the text. At XL a
// column that comes back at 768px under S comes back at 960px.
const { width } = useWindowSize({ includeScrollbar: true })
const atLeast = (px: number) => computed(() => width.value >= px * textScale.value)
export const atLeastSm = atLeast(breakpointsTailwind.sm)
export const atLeastMd = atLeast(breakpointsTailwind.md)
export const atLeastLg = atLeast(breakpointsTailwind.lg)
export const atLeastXl = atLeast(breakpointsTailwind.xl)
