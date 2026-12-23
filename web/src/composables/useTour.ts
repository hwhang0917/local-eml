import { useStorage } from '@vueuse/core'
import { singleKeyShortcuts } from '@/lib/keys'
import { useI18n } from 'vue-i18n'

const seen = useStorage('tour-seen', false)

// The running tour, so something more urgent (the app's close question) can
// put it away.
let active: { destroy: () => void } | null = null

/** Ends the tour if one is showing. */
export function stopTour() {
  active?.destroy()
  active = null
}

// Each key needs tour.<key>.title and tour.<key>.body in every locale, and,
// except 'shortcuts', an element with data-tour="<key>".
export const STEPS = [
  'library', 'attachments', 'contacts', 'import', 'export', 'stats', 'settings',
  'search', 'filters', 'dates', 'categories', 'saved', 'view', 'select',
  'shortcuts', 'help',
] as const

// In a narrow window the page links fold into the header's menu button, so
// their steps point at that button instead.
function target(key: string) {
  const sel = `[data-tour="${key}"]`
  return document.querySelector(sel) || !document.querySelector('[data-tour="nav-menu"]') ? sel : '[data-tour="nav-menu"]'
}

export function useTour() {
  const { t } = useI18n()

  // driver.js is ~50 KiB that most sessions never run, so it loads on demand
  // the first time a tour actually starts.
  async function start() {
    seen.value = true
    const [{ driver }] = await Promise.all([
      import('driver.js'),
      import('driver.js/dist/driver.css'),
    ])
    const tour = driver({
      // No sliding highlight between steps when the OS asks for less motion.
      animate: !window.matchMedia('(prefers-reduced-motion: reduce)').matches,
      showProgress: true,
      nextBtnText: t('tour.next'),
      prevBtnText: t('tour.prev'),
      doneBtnText: t('tour.done'),
      // driver.js fills in {{current}} and {{total}} itself.
      progressText: t('tour.progress', { current: '{{current}}', total: '{{total}}' }),
      // Nav first, left to right, then the library controls in the order they
      // sit in the filter bar, the selection checkbox at the head of the table,
      // then how to get the tour back. 'shortcuts' has no element on purpose:
      // keyboard keys live nowhere on screen, so driver.js shows it as a
      // centered popover.
      // There is nothing to teach there while single-key shortcuts are off.
      steps: STEPS.filter((key) => key !== 'shortcuts' || singleKeyShortcuts.value).map(
        (key) => ({
          ...(key === 'shortcuts' ? {} : { element: target(key) }),
          popover: { title: t(`tour.${key}.title`), description: t(`tour.${key}.body`) },
        }),
      ),
    })
    active = tour
    tour.drive()
  }

  function startIfFirstVisit() {
    if (!seen.value) void start()
  }

  return { start, startIfFirstVisit }
}
