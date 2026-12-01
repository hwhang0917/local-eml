// The built-in palette: one row per colour, seeded by the server and thereafter
// only renamed, the way Finder's colour tags work. Mirrors CategoryColors in
// internal/store/categories.go — that list is the authority; keep these two in
// step. Categories the user adds carry a "#rrggbb" colour instead (see
// isCustomColor) and are drawn with an inline style.
const CATEGORY_COLORS = ['red', 'orange', 'yellow', 'green', 'blue', 'purple', 'grey'] as const

export type CategoryColor = (typeof CATEGORY_COLORS)[number]

// Tailwind scans source for literal class names, so `bg-${color}-500` compiles
// to nothing. This map is the only place a token becomes a class.
//
// The 500 level reads against both the light (#ffffff) and dark (#1d1d1f)
// backgrounds, so no dark: variants are needed. Yellow goes a step lighter for
// contrast on white, and grey uses zinc to sit between the two backgrounds.
const DOT_CLASS: Record<CategoryColor, string> = {
  red: 'bg-red-500',
  orange: 'bg-orange-500',
  yellow: 'bg-yellow-400',
  green: 'bg-green-500',
  blue: 'bg-blue-500',
  purple: 'bg-purple-500',
  grey: 'bg-zinc-400',
}

const HEX = /^#[0-9a-f]{6}$/i

/** A user category's colour, as opposed to a palette word. */
export function isCustomColor(color: string | undefined): boolean {
  return !!color && HEX.test(color)
}

export function dotClass(color: string | undefined): string {
  if (isCustomColor(color)) return ''
  return DOT_CLASS[color as CategoryColor] ?? DOT_CLASS.grey
}

/** Inline fill for a custom colour; palette colours use dotClass instead. */
export function dotStyle(color: string | undefined): Record<string, string> | undefined {
  return isCustomColor(color) ? { backgroundColor: color! } : undefined
}

// Suggestions for a new category: the Tailwind hues the palette leaves out, at
// the same 500 weight as the built-ins, so a new dot sits beside the seven
// without looking borrowed from somewhere else. The page offers the first
// SUGGESTION_COUNT that no category uses yet. `key` names the colour under
// settings.color in the locales.
export const SUGGESTED_COLORS = [
  { key: 'teal', hex: '#14b8a6' },
  { key: 'sky', hex: '#0ea5e9' },
  { key: 'indigo', hex: '#6366f1' },
  { key: 'pink', hex: '#ec4899' },
  { key: 'lime', hex: '#84cc16' },
  { key: 'amber', hex: '#f59e0b' },
  { key: 'cyan', hex: '#06b6d4' },
  { key: 'violet', hex: '#8b5cf6' },
  { key: 'rose', hex: '#f43f5e' },
  { key: 'emerald', hex: '#10b981' },
  { key: 'fuchsia', hex: '#d946ef' },
  { key: 'brown', hex: '#a16207' },
  { key: 'slate', hex: '#64748b' },
] as const

export const SUGGESTION_COUNT = 10
