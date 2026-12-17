import { shallowRef, watchEffect } from 'vue'
import { colorVision, deltaE, DEFICIENCIES, separateColors, simulate, TOO_CLOSE, type Deficiency } from './colorVision'

// The built-in palette: one row per colour, seeded by the server and thereafter
// only renamed, the way Finder's colour tags work. Mirrors CategoryColors in
// internal/store/categories.go — that list is the authority; keep these two in
// step. Categories the user adds carry a "#rrggbb" colour instead (see
// isCustomColor). Both are drawn with an inline style from displayColor.

export const CATEGORY_COLORS = ['red', 'orange', 'yellow', 'green', 'blue', 'purple', 'grey'] as const

export type CategoryColor = (typeof CATEGORY_COLORS)[number]

// Display colours for the built-ins. Chosen (not Tailwind's 500s) so every
// pair stays apart for red-green and blue-yellow colour blindness as well as
// for normal vision: simulated, the closest pair is about 20 CIE76 units
// apart, where Tailwind's blue-500 and purple-500 were under 3 (one colour to
// a deuteranope) and red/green under 13. Each still reads as its name, and
// each is visible on both the light and the dark card. The ids stay the
// palette words, so changing a hex here never touches stored data.
export const PALETTE_HEX: Record<CategoryColor, string> = {
  red: '#d81423',
  orange: '#ff6a0d',
  yellow: '#ffd404',
  green: '#1bd453',
  blue: '#5884f8',
  purple: '#873dfd',
  grey: '#9f9fa9',
}

const HEX = /^#[0-9a-f]{6}$/i

/** A user category's colour, as opposed to a palette word. */
export function isCustomColor(color: string | undefined): boolean {
  return !!color && HEX.test(color)
}

/**
 * The colour a category is painted in. Palette words map through PALETTE_HEX;
 * a user's #hex is shown as picked, unless a colour vision setting is on and it
 * would look like another category to that kind of colour vision; then it is
 * nudged to the nearest colour that stands apart (see separateColors). Display only: the stored colour, the category:#hex filter
 * and backups keep the original.
 */
export function displayColor(color: string | undefined): string {
  if (!color) return ''
  if (!isCustomColor(color)) return PALETTE_HEX[color as CategoryColor] ?? PALETTE_HEX.grey
  if (colorVision.value === 'default') return color
  return separated.value.get(color.toLowerCase()) ?? color
}

// Display colours for the user's own categories under the current colour
// vision setting, recomputed when either changes. useCategories feeds it the
// category list (module scope there too, so this is set up once).
const separated = shallowRef(new Map<string, string>())

export function trackCategoryColors(colors: () => string[]) {
  watchEffect(() => {
    const cv = colorVision.value
    if (cv === 'default') {
      separated.value = new Map()
      return
    }
    separated.value = separateColors(
      colors().filter(isCustomColor),
      Object.values(PALETTE_HEX),
      DEFICIENCIES[cv],
    )
  })
}

/** Inline fill for a category dot. */
export function dotStyle(color: string | undefined): Record<string, string> | undefined {
  return color ? { backgroundColor: displayColor(color) } : undefined
}

/**
 * The first existing category a colour would be confused with, and by which
 * kind of colour vision. Checks normal vision too, so two near-identical
 * blues are caught for everyone. Returns null when the colour stands apart.
 */
export function confusableWith<T extends { color: string }>(
  hex: string,
  existing: T[],
): { category: T; vision: 'normal' | Deficiency } | null {
  const visions: ('normal' | Deficiency)[] = ['normal', 'deutan', 'protan', 'tritan']
  for (const vision of visions) {
    const look = (h: string) => (vision === 'normal' ? h : simulate(h, vision))
    const mine = look(hex)
    for (const c of existing) {
      // Compare against the colour as picked, not as shifted for display:
      // the warning is about the colours themselves.
      const theirs = isCustomColor(c.color) ? c.color : displayColor(c.color)
      if (deltaE(mine, look(theirs)) < TOO_CLOSE) return { category: c, vision }
    }
  }
  return null
}

/** Worst-case distance between two colours over normal and all three
 *  colour-blind simulations. */
function worstDistance(a: string, b: string): number {
  let m = deltaE(a, b)
  for (const d of ['deutan', 'protan', 'tritan'] as const) m = Math.min(m, deltaE(simulate(a, d), simulate(b, d)))
  return m
}

/**
 * Orders suggestions so each next one is the colour that stands furthest
 * from everything already in use (and already suggested), for every kind of
 * colour vision. The first few offered are then the safest picks.
 */
export function orderSuggestions<T extends { hex: string }>(candidates: readonly T[], used: string[]): T[] {
  const taken = used.map((c) => (isCustomColor(c) ? c : displayColor(c)))
  const left = [...candidates]
  const out: T[] = []
  while (left.length) {
    let best = 0
    let bestScore = -1
    left.forEach((s, i) => {
      const score = taken.length ? Math.min(...taken.map((t) => worstDistance(s.hex, t))) : 0
      if (score > bestScore) {
        bestScore = score
        best = i
      }
    })
    const [pick] = left.splice(best, 1)
    out.push(pick!)
    taken.push(pick!.hex)
  }
  return out
}

// Suggestions for a new category: the Tailwind hues the palette leaves out, at
// the same 500 weight as the built-ins, so a new dot sits beside the seven
// without looking borrowed from somewhere else. The page offers
// SUGGESTION_COUNT that no category uses yet, ordered by orderSuggestions so
// the first ones stay apart for colour-blind eyes too. `key` names the colour under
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
