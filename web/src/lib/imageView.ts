// The arithmetic behind ImagePreview: where an image sits in its stage and
// how zooming, moving and turning change that. No DOM in here.

export interface Size { w: number; h: number }
export interface Point { x: number; y: number }

export interface View {
  /** Screen pixels per image pixel. */
  scale: number
  /** The image centre's distance from the stage centre, in screen pixels. */
  x: number
  y: number
  /** Clockwise, in degrees: 0, 90, 180 or 270. */
  rotation: number
}

const MAX_ZOOM = 8
export const ZOOM_STEP = 1.25

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

/** The image's width and height as seen on screen at scale 1, turned. */
export function turnedSize(image: Size, rotation: number): Size {
  return rotation % 180 === 0 ? image : { w: image.h, h: image.w }
}

/**
 * The scale that shows the whole image. A photo or a small icon is never
 * blown up past its own pixels; a vector image has none, so it fills the stage.
 */
export function fitScale(image: Size, stage: Size, rotation: number, vector: boolean): number {
  const t = turnedSize(image, rotation)
  const fit = Math.min(stage.w / t.w, stage.h / t.h)
  return vector ? fit : Math.min(fit, 1)
}

/**
 * How far in and out zooming goes. The fitted size is always reachable. A
 * vector image is measured from its fitted size, since its own size says
 * little: a 24px icon already fills the stage at many times that.
 */
export function scaleLimits(fit: number, vector: boolean): { min: number; max: number } {
  return { min: Math.min(fit, 1), max: vector ? Math.max(fit, 1) * MAX_ZOOM : MAX_ZOOM }
}

/** How far the centre can move each way before an edge leaves the stage's edge. */
export function panRoom(view: View, image: Size, stage: Size): Point {
  const t = turnedSize(image, view.rotation)
  return {
    x: Math.max(0, (t.w * view.scale - stage.w) / 2),
    y: Math.max(0, (t.h * view.scale - stage.h) / 2),
  }
}

/** Keeps the image over the stage: centred when it fits, no gaps when it doesn't. */
export function clampPan(view: View, image: Size, stage: Size): View {
  const room = panRoom(view, image, stage)
  return { ...view, x: clamp(view.x, -room.x, room.x), y: clamp(view.y, -room.y, room.y) }
}

/**
 * Zooms to a scale, keeping whatever is under `at` (measured from the stage
 * centre) in place.
 */
export function zoomTo(view: View, scale: number, at: Point, limits: { min: number; max: number }): View {
  const next = clamp(scale, limits.min, limits.max)
  const ratio = next / view.scale
  return { ...view, scale: next, x: at.x - (at.x - view.x) * ratio, y: at.y - (at.y - view.y) * ratio }
}

/** A quarter turn about the stage centre, so the part being looked at stays in view. */
export function quarterTurn(view: View, clockwise: boolean): View {
  return clockwise
    ? { ...view, rotation: (view.rotation + 90) % 360, x: -view.y, y: view.x }
    : { ...view, rotation: (view.rotation + 270) % 360, x: view.y, y: -view.x }
}
