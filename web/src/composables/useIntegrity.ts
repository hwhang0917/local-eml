import { ref } from 'vue'
import { api, type IntegrityStatus } from '@/lib/api'

// Module scope, like useResync: leaving Settings mid-check must not lose the
// progress bar. The server runs the check either way; this only follows it.
const status = ref<IntegrityStatus | null>(null)
let polling: Promise<void> | null = null
const POLL_MS = 500

// Polls until the check finishes; callers share one loop.
function follow(): Promise<void> {
  polling ??= (async () => {
    try {
      while (status.value?.running) {
        await new Promise((r) => setTimeout(r, POLL_MS))
        status.value = await api.getIntegrity()
      }
    } finally {
      polling = null
    }
  })()
  return polling
}

export function useIntegrity() {
  // Loads the last result, and picks up a check that is still running (one
  // started in another tab, or before a reload).
  async function load() {
    status.value = await api.getIntegrity()
    void follow()
  }

  // Starts a check and resolves with the finished status.
  async function verify(): Promise<IntegrityStatus | null> {
    status.value = await api.verifyLibrary()
    await follow()
    return status.value
  }

  return { status, load, verify }
}
