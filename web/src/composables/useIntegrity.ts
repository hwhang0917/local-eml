import { ref } from 'vue'
import { api, type IntegrityStatus } from '@/lib/api'

// Module scope, like useResync: leaving Settings mid-check must not lose the
// progress bar. The server runs the check either way; this only follows it.
const status = ref<IntegrityStatus | null>(null)
let polling: Promise<void> | null = null
const POLL_MS = 500

// Polls until the check finishes; callers share one loop. The reset runs in
// .finally(), a later tick, so it can't land before the assignment: when no
// check is running the loop ends at once, and a reset inside the async body
// would run first and leave a settled promise behind that every later call
// returned without polling.
function follow(): Promise<void> {
  if (!polling) {
    polling = (async () => {
      while (status.value?.running) {
        await new Promise((r) => setTimeout(r, POLL_MS))
        try {
          status.value = await api.getIntegrity()
        } catch (e) {
          // Free the button rather than leave it spinning; the server keeps
          // the result, and the next visit to the page shows it.
          if (status.value) status.value = { ...status.value, running: false }
          throw e
        }
      }
    })().finally(() => {
      polling = null
    })
  }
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
