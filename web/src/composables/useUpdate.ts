import { computed, ref } from 'vue'
import { api, type UpdateNotice, type UpdateProgress, type UpdateStatus } from '@/lib/api'
import { expectRestart } from '@/composables/useHealth'
import { useSession } from '@/composables/useSession'

// Shared by the About page's update box and the app-wide new-version banner,
// so both show the same check result and the same install progress.

const status = ref<UpdateStatus | null>(null)
const checking = ref(false)
const checkError = ref<unknown>(null)
const notice = ref<UpdateNotice | null>(null)
const progress = ref<UpdateProgress | null>(null)
// Set when a poll fails mid-install: the server is going down to restart.
const restarting = ref(false)

const POLL_MS = 500
// How often an open window looks for a new release again.
const RECHECK_MS = 6 * 60 * 60_000
// How long "Later" hides the banner.
export const SNOOZE_MS = 3 * 24 * 60 * 60_000

const BUSY: UpdateProgress['phase'][] = ['preparing', 'downloading', 'verifying', 'installing', 'restarting']

const installing = computed(() => restarting.value || (progress.value != null && BUSY.includes(progress.value.phase)))

let pollTimer: number | null = null
let started = false
// Ticks so the banner reappears when a snooze runs out in an open window.
const now = ref(Date.now())

async function check(force = false) {
  checking.value = true
  checkError.value = null
  try {
    status.value = await api.checkUpdate(force)
  } catch (e) {
    checkError.value = e
  } finally {
    checking.value = false
  }
  return status.value
}

function stopPolling() {
  if (pollTimer != null) window.clearTimeout(pollTimer)
  pollTimer = null
}

// Polls the install until it fails or the server goes down to restart. A
// reload in the middle picks it back up through start().
async function poll(onFail?: (err: string) => void) {
  stopPolling()
  try {
    const p = await api.updateProgress()
    progress.value = p
    if (p.phase === 'restarting') {
      restarting.value = true
      // useHealth polls fast until the new binary answers, then reloads the
      // page onto its assets.
      expectRestart()
      return
    }
    if (p.phase === 'failed') {
      onFail?.(p.error ?? '')
      return
    }
    if (p.phase === 'idle') return
  } catch {
    // The server stops answering as it restarts, sometimes before a poll
    // saw "restarting".
    if (installing.value) {
      restarting.value = true
      expectRestart()
      return
    }
  }
  pollTimer = window.setTimeout(() => poll(onFail), POLL_MS)
}

/** Starts the install; onFail gets the server's error if it fails later. */
async function install(onFail?: (err: string) => void) {
  restarting.value = false
  progress.value = await api.installUpdate()
  void poll(onFail)
}

async function saveNotice(n: UpdateNotice) {
  notice.value = n
  notice.value = await api.putUpdateNotice(n)
}

function snooze() {
  if (!notice.value) return
  return saveNotice({ ...notice.value, snoozed_until: new Date(Date.now() + SNOOZE_MS).toISOString() })
}

function skip() {
  if (!notice.value || !status.value?.latest) return
  return saveNotice({ ...notice.value, skipped: status.value.latest, snoozed_until: undefined })
}

const bannerVisible = computed(() => {
  const s = status.value
  const n = notice.value
  if (!s?.has_update || !s.latest || !n || installing.value) return false
  if (n.skipped === s.latest) return false
  if (n.snoozed_until && Date.parse(n.snoozed_until) > now.value) return false
  return true
})

/**
 * Called once by the app shell: picks up an install already running (after a
 * reload) and, unless turned off, looks for a new release for the banner.
 */
async function start() {
  if (started) return
  started = true
  const { ready, isDemo, isOffline } = useSession()
  await ready
  // The demo has no network and refuses /api/update/*; Offline mode means
  // nothing asks GitHub.
  if (isDemo.value) return
  try {
    const p = await api.updateProgress()
    if (BUSY.includes(p.phase)) {
      progress.value = p
      void poll()
    } else if (p.phase === 'failed') {
      // Shown on the About page with a "Try again" button.
      progress.value = p
    }
  } catch {
    /* an older or unreachable server: nothing to resume */
  }
  if (isOffline.value) return
  try {
    notice.value = await api.getUpdateNotice()
  } catch {
    return
  }
  const tick = async () => {
    now.value = Date.now()
    if (notice.value?.auto_check && !isOffline.value) await check(false)
  }
  await tick()
  window.setInterval(tick, RECHECK_MS)
}

export function useUpdate() {
  return {
    status,
    checking,
    checkError,
    notice,
    progress,
    installing,
    restarting,
    bannerVisible,
    check,
    install,
    poll,
    saveNotice,
    snooze,
    skip,
    start,
  }
}

