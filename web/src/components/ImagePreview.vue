<script setup lang="ts">
// One image attachment, with zoom, drag to move, quarter turns and a choice
// of background for transparent images. Only the view changes, never the file.
//
// The image, SVG included, is only ever the src of an <img>: there a browser
// runs no scripts and loads nothing the SVG points at. Never put an
// attachment's SVG markup into the page.
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useElementSize, useEventListener, useStorage } from '@vueuse/core'
import { Grid2x2, Moon, RotateCcw, RotateCw, Scan, Sun, ZoomIn, ZoomOut } from '@lucide/vue'
import {
  ZOOM_STEP, clampPan, fitScale, panRoom, quarterTurn, scaleLimits, zoomTo,
  type Point, type Size, type View,
} from '@/lib/imageView'
import { ignoreShortcut, keyHint } from '@/lib/keys'
import { buttonClass } from '@/lib/utils'

const props = defineProps<{
  src: string
  downloadUrl: string
  name?: string
  /** An SVG: sharp at any size, so it may be enlarged to fill the stage. */
  vector?: boolean
  /**
   * The preview has the window to itself (the attachment browser's dialog):
   * the wheel zooms without Ctrl and shortcuts work without focus.
   */
  standalone?: boolean
}>()
const { t, n } = useI18n()

const root = ref<HTMLElement | null>(null)
const stageEl = ref<HTMLElement | null>(null)
const { width: stageW, height: stageH } = useElementSize(stageEl)
const stage = computed<Size>(() => ({ w: stageW.value, h: stageH.value }))

const image = ref<Size | null>(null)
const failed = ref(false)
function onLoad(e: Event) {
  const img = e.target as HTMLImageElement
  // Some browsers report 0×0 for an SVG without a size of its own.
  image.value = { w: img.naturalWidth || 300, h: img.naturalHeight || 150 }
}

// While `fitted`, the scale follows the stage (window resize, full screen).
const fitted = ref(true)
const free = ref<View>({ scale: 1, x: 0, y: 0, rotation: 0 })
const ready = computed(() => !!image.value && stage.value.w > 0 && stage.value.h > 0)
const fit = computed(() =>
  ready.value ? fitScale(image.value!, stage.value, free.value.rotation, !!props.vector) : 1)
const limits = computed(() => scaleLimits(fit.value, !!props.vector))
const view = computed<View>(() => {
  if (!ready.value) return free.value
  if (fitted.value) return { scale: fit.value, x: 0, y: 0, rotation: free.value.rotation }
  return clampPan(free.value, image.value!, stage.value)
})
const room = computed(() => ready.value ? panRoom(view.value, image.value!, stage.value) : { x: 0, y: 0 })
const movable = computed(() => room.value.x > 0 || room.value.y > 0)

function show(next: View) {
  if (!ready.value) return
  free.value = clampPan(next, image.value!, stage.value)
  fitted.value = false
}
function zoom(scale: number, at: Point = { x: 0, y: 0 }) {
  show(zoomTo(view.value, scale, at, limits.value))
}
function showFit() {
  fitted.value = true
}
function rotate(clockwise: boolean) {
  const next = quarterTurn(view.value, clockwise)
  if (fitted.value) free.value = next
  else show(next)
}
function toggleZoom(at: Point) {
  if (fitted.value) zoom(Math.max(1, fit.value * 2), at)
  else showFit()
}

const canZoomIn = computed(() => view.value.scale < limits.value.max)
const canZoomOut = computed(() => view.value.scale > limits.value.min)
const percent = computed(() => `${n(Math.round(view.value.scale * 100))}%`)

// The size is set as width and height, not a CSS scale(), so an SVG is
// redrawn at the size shown instead of being a stretched bitmap.
const imageStyle = computed(() => {
  if (!ready.value) return { visibility: 'hidden' as const }
  const v = view.value
  return {
    width: `${image.value!.w * v.scale}px`,
    height: `${image.value!.h * v.scale}px`,
    transform: `translate(-50%, -50%) translate(${v.x}px, ${v.y}px) rotate(${v.rotation}deg)`,
  }
})

// --- pointer, wheel and trackpad ---

function fromCentre(e: { clientX: number; clientY: number }): Point {
  const r = stageEl.value!.getBoundingClientRect()
  return { x: e.clientX - r.left - r.width / 2, y: e.clientY - r.top - r.height / 2 }
}

const pointers = new Map<number, Point>()
const dragging = ref(false)

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0) return
  pointers.set(e.pointerId, fromCentre(e))
  stageEl.value!.setPointerCapture(e.pointerId)
  dragging.value = true
}
function onPointerMove(e: PointerEvent) {
  const before = pointers.get(e.pointerId)
  if (!before) return
  const now = fromCentre(e)
  const other = [...pointers].find(([id]) => id !== e.pointerId)?.[1]
  pointers.set(e.pointerId, now)
  if (other) {
    // Pinch: scale by how the fingers spread, and follow their midpoint.
    const spread = Math.hypot(before.x - other.x, before.y - other.y)
    if (spread === 0) return
    const ratio = Math.hypot(now.x - other.x, now.y - other.y) / spread
    const mid = { x: (before.x + other.x) / 2, y: (before.y + other.y) / 2 }
    const v = zoomTo(view.value, view.value.scale * ratio, mid, limits.value)
    show({ ...v, x: v.x + (now.x - before.x) / 2, y: v.y + (now.y - before.y) / 2 })
  } else if (movable.value) {
    const v = view.value
    show({ ...v, x: v.x + now.x - before.x, y: v.y + now.y - before.y })
  }
}
function onPointerEnd(e: PointerEvent) {
  pointers.delete(e.pointerId)
  dragging.value = pointers.size > 0
}

function onWheel(e: WheelEvent) {
  // A trackpad pinch arrives as a wheel with ctrlKey set. Inside an email's
  // page a plain wheel scrolls that page.
  if (!props.standalone && !e.ctrlKey && !e.metaKey) return
  e.preventDefault()
  const px = e.deltaMode === WheelEvent.DOM_DELTA_LINE ? e.deltaY * 16 : e.deltaY
  const step = Math.min(50, Math.max(-50, px))
  zoom(view.value.scale * Math.exp(-step * (e.ctrlKey ? 0.01 : 0.004)), fromCentre(e))
}

// Safari and the macOS app window report a trackpad pinch as their own
// gesture events. On a touch screen the pointers above already cover it.
type GestureEvent = UIEvent & { scale: number; clientX: number; clientY: number }
let gestureStart = 1
useEventListener(stageEl, 'gesturestart' as never, (e: GestureEvent) => {
  e.preventDefault()
  gestureStart = view.value.scale
})
useEventListener(stageEl, 'gesturechange' as never, (e: GestureEvent) => {
  e.preventDefault()
  if (pointers.size === 0) zoom(gestureStart * e.scale, fromCentre(e))
})

// --- keyboard ---

const ARROWS: Record<string, Point> = {
  ArrowLeft: { x: 1, y: 0 },
  ArrowRight: { x: -1, y: 0 },
  ArrowUp: { x: 0, y: 1 },
  ArrowDown: { x: 0, y: -1 },
}

function runKey(key: string): boolean {
  const arrow = ARROWS[key]
  if (arrow) {
    // At fit the arrows keep their usual job (the previous or next email).
    if (!movable.value) return false
    const v = view.value
    show({ ...v, x: v.x + arrow.x * 60, y: v.y + arrow.y * 60 })
  } else if (key === '+' || key === '=') zoom(view.value.scale * ZOOM_STEP)
  else if (key === '-' || key === '_') zoom(view.value.scale / ZOOM_STEP)
  else if (key === '0') showFit()
  else if (key === '1') zoom(1)
  else if (key === 'r') rotate(true)
  else if (key === 'R') rotate(false)
  else if (key === 'b') nextBackground()
  else return false
  return true
}
// Capture, so a key used here doesn't also reach the page's own shortcuts.
useEventListener(window, 'keydown', (e: KeyboardEvent) => {
  if (failed.value || ignoreShortcut(e)) return
  if (!props.standalone && !root.value?.contains(e.target as Node)) return
  if (!runKey(e.key)) return
  e.preventDefault()
  e.stopPropagation()
}, { capture: true })

onBeforeUnmount(() => pointers.clear())

// --- background ---

const BACKGROUNDS = ['checker', 'light', 'dark'] as const
type Background = (typeof BACKGROUNDS)[number]
const stored = useStorage<string>('image-preview-background', 'checker')
const background = computed<Background>(() => BACKGROUNDS.find((b) => b === stored.value) ?? 'checker')
function nextBackground() {
  stored.value = BACKGROUNDS[(BACKGROUNDS.indexOf(background.value) + 1) % BACKGROUNDS.length]
}
const backgroundIcon = computed(() => ({ checker: Grid2x2, light: Sun, dark: Moon })[background.value])
const backgroundLabel = computed(() => t(`viewer.image_preview.background_${background.value}`))

const tool = `inline-flex h-8 min-w-8 shrink-0 items-center justify-center rounded-sm text-muted-foreground
  hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring
  disabled:pointer-events-none disabled:opacity-40`
</script>

<template>
  <div v-if="failed" class="flex flex-col items-start gap-3 p-4" role="alert">
    <p class="text-sm text-muted-foreground">{{ t('viewer.image_preview.failed') }}</p>
    <a :href="downloadUrl" :class="buttonClass('outline', 'sm')">{{ t('viewer.download') }}</a>
  </div>
  <div v-else ref="root" class="flex h-[var(--preview-h,70vh)] min-h-48 flex-col overflow-hidden rounded-md border"
    data-testid="image-preview">
    <div role="toolbar" :aria-label="t('viewer.image_preview.toolbar')"
      class="flex shrink-0 flex-wrap items-center justify-center gap-1 border-b px-2 py-1">
      <button type="button" :class="tool" :disabled="!canZoomOut" :title="t('viewer.image_preview.zoom_out') + keyHint('-')"
        :aria-label="t('viewer.image_preview.zoom_out')" @click="zoom(view.scale / ZOOM_STEP)">
        <ZoomOut class="h-4 w-4" />
      </button>
      <button type="button" :class="[tool, 'w-14 text-xs tabular-nums']" :title="t('viewer.image_preview.actual_size') + keyHint('1')"
        :aria-label="`${percent}. ${t('viewer.image_preview.actual_size')}`" data-testid="image-zoom" @click="zoom(1)">
        {{ percent }}
      </button>
      <button type="button" :class="tool" :disabled="!canZoomIn" :title="t('viewer.image_preview.zoom_in') + keyHint('+')"
        :aria-label="t('viewer.image_preview.zoom_in')" @click="zoom(view.scale * ZOOM_STEP)">
        <ZoomIn class="h-4 w-4" />
      </button>
      <button type="button" :class="tool" :title="t('viewer.image_preview.fit') + keyHint('0')"
        :aria-label="t('viewer.image_preview.fit')" :aria-pressed="fitted" @click="showFit">
        <Scan class="h-4 w-4" />
      </button>
      <span class="mx-1 h-5 w-px bg-border" aria-hidden="true"></span>
      <button type="button" :class="tool" :title="t('viewer.image_preview.rotate_left') + keyHint('Shift+R')"
        :aria-label="t('viewer.image_preview.rotate_left')" @click="rotate(false)">
        <RotateCcw class="h-4 w-4" />
      </button>
      <button type="button" :class="tool" :title="t('viewer.image_preview.rotate_right') + keyHint('R')"
        :aria-label="t('viewer.image_preview.rotate_right')" @click="rotate(true)">
        <RotateCw class="h-4 w-4" />
      </button>
      <span class="mx-1 h-5 w-px bg-border" aria-hidden="true"></span>
      <button type="button" :class="tool" :title="backgroundLabel + keyHint('B')" :aria-label="backgroundLabel"
        data-testid="image-background" @click="nextBackground">
        <component :is="backgroundIcon" class="h-4 w-4" />
      </button>
    </div>
    <!-- At fit a finger still scrolls the page; once zoomed in it moves the image. -->
    <div
      ref="stageEl"
      tabindex="0"
      role="group"
      :aria-label="t('viewer.image_preview.stage')"
      class="stage relative min-h-0 flex-1 select-none overflow-hidden outline-none
        focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      :class="[`stage-${background}`, movable ? (dragging ? 'cursor-grabbing' : 'cursor-grab') : '']"
      :style="{ touchAction: movable || standalone ? 'none' : 'pan-y' }"
      :data-background="background"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerEnd"
      @pointercancel="onPointerEnd"
      @wheel="onWheel"
      @dblclick="toggleZoom(fromCentre($event))"
    >
      <img :src="src" :alt="name" draggable="false" class="absolute left-1/2 top-1/2 max-w-none"
        :style="imageStyle" @load="onLoad" @error="failed = true" />
    </div>
  </div>
</template>

<style scoped>
/* Mid greys, not the usual white and light grey: a white logo has to show up
   on it as well as a black one. The same in both themes, like the other two. */
.stage-checker {
  background: repeating-conic-gradient(#808080 0% 25%, #999 0% 50%) 50% / 20px 20px;
}
.stage-light {
  background: #fff;
}
.stage-dark {
  background: #1d1d1f;
}
</style>
