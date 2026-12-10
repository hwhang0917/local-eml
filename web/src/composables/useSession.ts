import { computed, ref } from 'vue'
import { api, type SessionInfo } from '@/lib/api'

// One fetch per page life, shared by the banner and the Privacy page. The mode
// can't change without a restart, which reloads the page anyway; Offline mode
// can, and the Privacy page refreshes this after changing it.
const session = ref<SessionInfo | null>(null)
let loaded: Promise<void> | null = null

async function refresh() {
  try {
    session.value = await api.getSession()
  } catch {
    // The offline banner already covers an unreachable server.
  }
}

// A temporary session throws the whole library away on exit, so deleting
// single messages is pointless there, unless the session is being kept.
// False until the mode is known.
const canDeleteMail = computed(
  () => session.value != null && (session.value.mode !== 'temporary' || session.value.session_kept),
)

// The browser versions (LOCAL_EML_DEMO=1, own or app) grey out everything that
// needs a network or the desktop (see DesktopOnly). isWebApp is the one that
// keeps its library between visits.
const isDemo = computed(() => session.value?.demo === true)
const isWebApp = computed(() => session.value?.web_app === true)
// Offline mode (Settings → Privacy): everything that would connect to the
// internet is greyed out; the server refuses it as well.
const isOffline = computed(() => session.value?.offline?.on === true)

export function useSession() {
  if (!loaded) loaded = refresh()
  return { session, canDeleteMail, isDemo, isWebApp, isOffline, ready: loaded, refresh }
}
