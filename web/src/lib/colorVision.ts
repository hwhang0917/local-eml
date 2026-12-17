import { useStorage } from '@vueuse/core'

/**
 * Colour vision setting. "default" keeps colour as the only cue where the app
 * already picks colours that stay apart for colour-blind eyes. The other two
 * add a second cue everywhere colour carries meaning: a letter on each
 * category dot, a pattern on each chart part, and user-picked category colours
 * that would look alike to that kind of colour vision nudged apart.
 *
 * "red-green" covers deuteranopia and protanopia (about 1 in 12 men),
 * "blue-yellow" covers tritanopia (rare, but the colours it confuses differ).
 */
export type ColorVision = 'default' | 'red-green' | 'blue-yellow'

export const COLOR_VISIONS: readonly ColorVision[] = ['default', 'red-green', 'blue-yellow']

export const colorVision = useStorage<ColorVision>('settings-color-vision', 'default')

// --- Simulation -------------------------------------------------------------
//
// Machado, Oliveira & Fernandes (2009) matrices at full severity, applied in
// linear RGB. Used to warn when a picked colour looks like one already in use,
// and to move user colours that would look alike apart for display.

export type Deficiency = 'deutan' | 'protan' | 'tritan'

const MATRIX: Record<Deficiency, number[][]> = {
  protan: [
    [0.152286, 1.052583, -0.204868],
    [0.114503, 0.786281, 0.099216],
    [-0.003882, -0.048116, 1.051998],
  ],
  deutan: [
    [0.367322, 0.860646, -0.227968],
    [0.280085, 0.672501, 0.047413],
    [-0.01182, 0.04294, 0.968881],
  ],
  tritan: [
    [1.255528, -0.076749, -0.178779],
    [-0.078411, 0.930809, 0.147602],
    [0.004733, 0.691367, 0.3039],
  ],
}

/** Which simulations a setting stands for. */
export const DEFICIENCIES: Record<Exclude<ColorVision, 'default'>, Deficiency[]> = {
  'red-green': ['deutan', 'protan'],
  'blue-yellow': ['tritan'],
}

type RGB = [number, number, number]

const toLinear = (c: number) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
const toSrgb = (c: number) => {
  const v = Math.min(1, Math.max(0, c))
  return v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055
}

export function parseHex(hex: string): RGB {
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255) as RGB
}

export function toHex(rgb: RGB): string {
  return '#' + rgb.map((v) => Math.round(Math.min(1, Math.max(0, v)) * 255).toString(16).padStart(2, '0')).join('')
}

const apply = (m: number[][], v: RGB): RGB =>
  m.map((r) => r[0]! * v[0] + r[1]! * v[1] + r[2]! * v[2]) as RGB

/** How a colour looks with the given colour vision deficiency. */
export function simulate(hex: string, d: Deficiency): string {
  const lin = parseHex(hex).map(toLinear) as RGB
  return toHex(apply(MATRIX[d], lin).map(toSrgb) as RGB)
}

function toLab(hex: string): RGB {
  const [r, g, b] = parseHex(hex).map(toLinear) as RGB
  const x = (0.4124 * r + 0.3576 * g + 0.1805 * b) / 0.95047
  const y = 0.2126 * r + 0.7152 * g + 0.0722 * b
  const z = (0.0193 * r + 0.1192 * g + 0.9505 * b) / 1.08883
  const f = (t: number) => (t > 0.008856 ? Math.cbrt(t) : 7.787 * t + 16 / 116)
  return [116 * f(y) - 16, 500 * (f(x) - f(y)), 200 * (f(y) - f(z))]
}

/** CIE76 colour difference. Around 2 is just noticeable; under ~12 two
 *  small dots read as the same colour. */
export function deltaE(a: string, b: string): number {
  const [l1, a1, b1] = toLab(a)
  const [l2, a2, b2] = toLab(b)
  return Math.hypot(l1 - l2, a1 - a2, b1 - b2)
}

/** Below this, two category dots read as one colour at list size. */
export const TOO_CLOSE = 12

// --- Keeping user colours apart -------------------------------------------

function toOklch(hex: string): RGB {
  const [r, g, b] = parseHex(hex).map(toLinear) as RGB
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b)
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b)
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b)
  const L = 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s
  const A = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s
  const B = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s
  return [L, Math.hypot(A, B), (Math.atan2(B, A) * 180) / Math.PI]
}

/** OKLCH to hex, lowering chroma until the colour fits in sRGB. */
function fromOklch(L: number, C: number, h: number): string {
  for (let c = C; c >= 0; c -= 0.01) {
    const a = c * Math.cos((h * Math.PI) / 180)
    const b = c * Math.sin((h * Math.PI) / 180)
    const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3
    const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3
    const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3
    const rgb: RGB = [
      4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
      -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
      -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
    ]
    if (rgb.every((v) => v >= -0.0005 && v <= 1.0005)) return toHex(rgb.map(toSrgb) as RGB)
  }
  return toHex([L, L, L].map(toSrgb) as RGB)
}

/** Smallest difference between `hex` and any of `others`, as seen with each
 *  of the given deficiencies (the worst case counts). */
function closest(hex: string, others: string[], ds: Deficiency[]): number {
  let min = Infinity
  for (const d of ds) {
    const mine = simulate(hex, d)
    for (const o of others) min = Math.min(min, deltaE(mine, simulate(o, d)))
  }
  return min
}

/** Above this, a colour is left as the user picked it. */
const COMFORTABLE = 20

/**
 * Display colours for user-picked category colours under a colour vision
 * setting. Each colour, in order, is checked against the fixed colours and
 * the ones placed before it; one that would look like a neighbour is moved
 * to the nearby lightness/hue that stands furthest apart, preferring small
 * moves. Colours that already stand apart are kept exactly.
 */
export function separateColors(custom: string[], fixed: string[], ds: Deficiency[]): Map<string, string> {
  const out = new Map<string, string>()
  const placed = [...fixed]
  for (const hex of custom) {
    let best = hex
    let bestScore = closest(hex, placed, ds)
    if (bestScore < COMFORTABLE) {
      const [L, C, h] = toOklch(hex)
      const original = bestScore
      bestScore = -Infinity
      for (const dl of [0, -0.08, 0.08, -0.16, 0.16, -0.24, 0.24]) {
        for (const dh of [0, -25, 25, -50, 50, -90, 90]) {
          const nl = L + dl
          if (nl < 0.3 || nl > 0.93) continue
          const cand = fromOklch(nl, C, h + dh)
          // Gain in separation, less a little for straying from the pick.
          const score = Math.min(closest(cand, placed, ds), COMFORTABLE * 2) - 0.25 * deltaE(cand, hex)
          if (score > bestScore) {
            bestScore = score
            best = cand
          }
        }
      }
      if (closest(best, placed, ds) <= original) best = hex
    }
    out.set(hex.toLowerCase(), best)
    placed.push(best)
  }
  return out
}

/** Black or white, whichever reads better on the given fill. */
export function inkFor(hex: string): string {
  const [r, g, b] = parseHex(hex).map(toLinear) as RGB
  const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b
  return lum > 0.3 ? '#1d1d1f' : '#ffffff'
}
