// Fill patterns for chart parts, the second cue next to colour when a colour
// vision setting is on (see colorVision.ts). Pattern n goes with --series-n,
// so a slot keeps both its colour and its pattern wherever it appears: the
// storage bar, the disk bar and their legends. 0 is plain.
//
// Lines are drawn in the card colour, the same as the 2px gaps between
// parts, so they read as cut-outs in light and dark themes alike.

export const PATTERN_COUNT = 8

/** Slot of a series colour, for picking its pattern. */
export function patternFor(color: string): number {
  const m = /--series-(\d)/.exec(color)
  if (m) return Number(m[1])
  return color.includes('--series-neutral') ? 7 : 0
}

const INK = 'var(--card)'

/** SVG path drawn over a 6x6 tile, in tile units. */
export const SVG_PATTERN: Record<number, { d?: string; dots?: boolean }> = {
  1: { d: 'M-1,1 l2,-2 M0,6 l6,-6 M5,7 l2,-2' }, // diagonal /
  2: { dots: true },
  3: { d: 'M0,1.5 h6 M0,4.5 h6' }, // horizontal
  4: { d: 'M-1,5 l2,2 M0,0 l6,6 M5,-1 l2,2' }, // diagonal \
  5: { d: 'M0,3 h6 M3,0 v6' }, // grid
  6: { d: 'M1.5,0 v6 M4.5,0 v6' }, // vertical
  7: { d: 'M0,0 l6,6 M6,0 l-6,6' }, // cross-hatch
}

/** The same patterns for HTML swatches (legends). */
export function cssPattern(n: number): Record<string, string> {
  const line = (deg: number) =>
    `repeating-linear-gradient(${deg}deg, ${INK} 0 1px, transparent 1px 3.5px)`
  switch (n) {
    case 1: return { backgroundImage: line(-45) }
    case 2: return { backgroundImage: `radial-gradient(${INK} 0.9px, transparent 1.1px)`, backgroundSize: '3.5px 3.5px' }
    case 3: return { backgroundImage: line(0) }
    case 4: return { backgroundImage: line(45) }
    case 5: return { backgroundImage: `${line(0)}, ${line(90)}` }
    case 6: return { backgroundImage: line(90) }
    case 7: return { backgroundImage: `${line(45)}, ${line(-45)}` }
    default: return {}
  }
}
