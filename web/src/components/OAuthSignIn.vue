<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/lib/api'
import type { OAuthLogin, OAuthProvider } from '@/lib/api'
import Button from '@/components/ui/Button.vue'
import { cn, fieldClass } from '@/lib/utils'

/**
 * Signs in to a Microsoft account (Outlook.com, Hotmail, Microsoft 365) or a
 * Google account (Gmail, Google Workspace) for IMAP import. The browser way
 * opens the provider's page, which sends the browser back to this computer
 * when done; the code way (Microsoft only) shows a code to type on
 * microsoft.com/devicelogin from any device. v-model holds the sign-in,
 * which the form sends as oauth_login once it is done.
 */
const props = defineProps<{
  provider: OAuthProvider
  /** This build can sign in with the provider. */
  configured: boolean
  /** The provider has a sign-in with a code typed on another device. */
  device?: boolean
  /** The selected profile already keeps a sign-in for background sync. */
  stored: boolean
  /**
   * The mailbox address in the form, if any: it pre-fills the provider's
   * page and names the account of a kept sign-in.
   */
  account?: string
}>()
const login = defineModel<OAuthLogin | null>({ default: null })

const { t, te } = useI18n()
// Provider-specific text: import.google_* for Google where it exists, else
// the Microsoft wording, which is written to fit any provider.
function pt(key: string, params?: Record<string, unknown>) {
  const own = `import.${props.provider === 'google' ? 'google' : 'ms'}_${key}`
  return t(te(own) ? own : `import.ms_${key}`, params ?? {})
}
const starting = ref(false)
const startError = ref('')
// "Sign in again" over a stored or finished sign-in.
const redo = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined

const pending = computed(() => login.value?.status === 'pending')
const done = computed(() => login.value?.status === 'done' && !redo.value)
const failed = computed(() => login.value?.status === 'error')

function stopPolling() {
  if (timer) clearTimeout(timer)
  timer = undefined
}

async function poll() {
  const cur = login.value
  if (!cur || cur.status !== 'pending') return
  try {
    const next = await api.oauthLogin(props.provider, cur.id)
    // Cancelled or replaced while the request was out.
    if (login.value?.id !== cur.id) return
    login.value = next
  } catch (e) {
    if (login.value?.id !== cur.id) return
    login.value = { ...cur, status: 'error', error: String(e) }
  }
  if (login.value?.status === 'pending') timer = setTimeout(poll, 1500)
}

async function start(mode: 'browser' | 'device') {
  stopPolling()
  starting.value = true
  startError.value = ''
  try {
    const l = await api.startOAuthLogin(props.provider, mode, props.account?.trim() || undefined)
    login.value = l
    redo.value = false
    // Still within the click's user activation, so browsers let it open.
    // In the app window, the page opens in a window of its own.
    if (mode === 'browser' && l.auth_url) window.open(l.auth_url, '_blank', 'noopener')
    timer = setTimeout(poll, 1500)
  } catch (e) {
    startError.value = String(e)
  } finally {
    starting.value = false
  }
}

// Local Eml on another computer (a server): the provider sends the browser
// to that computer's loopback address, which this browser can't reach. The
// failed page's address still carries the code, so it can be pasted here.
const pasted = ref('')
const pasting = ref(false)
const pasteError = ref('')
async function completeFromAddress() {
  const cur = login.value
  const address = pasted.value.trim()
  if (!cur || !address) return
  pasting.value = true
  pasteError.value = ''
  try {
    const next = await api.completeOAuthLogin(props.provider, cur.id, address)
    if (login.value?.id !== cur.id) return
    stopPolling()
    login.value = next
    pasted.value = ''
    if (next.status === 'pending') timer = setTimeout(poll, 1500)
  } catch (e) {
    // The server's reasons are English; a wrong or partial address is the
    // usual one, so say that in the page's language.
    const msg = String(e)
    pasteError.value = /different sign-in|no sign-in code/.test(msg) ? t('import.oauth_paste_wrong') : msg
  } finally {
    pasting.value = false
  }
}

function cancel() {
  stopPolling()
  const cur = login.value
  login.value = null
  if (cur?.status === 'pending') void api.cancelOAuthLogin(props.provider, cur.id).catch(() => {})
}

async function copyCode() {
  if (login.value?.user_code) await navigator.clipboard?.writeText(login.value.user_code).catch(() => {})
}

watch(
  () => login.value?.status,
  (s) => {
    if (s !== 'pending') stopPolling()
  },
)
onUnmounted(stopPolling)
</script>

<template>
  <div class="rounded-md border border-border bg-muted/30 p-3 space-y-2 text-sm" data-testid="oauth-signin" :data-provider="provider">
    <p v-if="!configured" class="text-amber-600" role="status">{{ pt('not_configured') }}</p>

    <!-- Signed in now, or kept from before -->
    <template v-else-if="(done || (stored && !login && !redo)) && !pending">
      <p class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span class="text-emerald-700 dark:text-emerald-400 font-medium">✓</span>
        <span v-if="done && login?.email">{{ pt('signed_in_as', { email: login.email }) }}</span>
        <span v-else-if="done">{{ pt('signed_in') }}</span>
        <span v-else-if="account">{{ pt('signed_in_stored_as', { email: account }) }}</span>
        <span v-else>{{ pt('signed_in_stored') }}</span>
        <button type="button" class="text-xs underline text-muted-foreground hover:text-foreground" @click="redo = true; login = null">
          {{ pt('sign_in_again') }}
        </button>
      </p>
    </template>

    <!-- Waiting for the browser -->
    <template v-else-if="pending && login?.mode === 'browser'">
      <p>{{ pt('waiting_browser') }}</p>
      <div class="flex flex-wrap items-center gap-3">
        <a
          :href="login.auth_url"
          target="_blank"
          rel="noopener noreferrer"
          class="text-xs underline"
        >{{ pt('open_again') }}</a>
        <button type="button" class="text-xs underline text-muted-foreground hover:text-foreground" @click="cancel">
          {{ t('import.cancel') }}
        </button>
      </div>
      <details class="pt-1" data-testid="oauth-paste">
        <summary class="w-fit cursor-pointer select-none text-xs text-muted-foreground hover:text-foreground">
          {{ t('import.oauth_paste_summary') }}
        </summary>
        <div class="mt-2 space-y-2">
          <p class="text-xs text-muted-foreground">{{ t('import.oauth_paste_help') }}</p>
          <form class="flex gap-2" @submit.prevent="completeFromAddress">
            <input
              v-model="pasted"
              :class="cn(fieldClass, 'h-9 text-xs font-mono')"
              placeholder="http://127.0.0.1:…/?state=…&code=…"
              autocomplete="off"
              spellcheck="false"
              :aria-label="t('import.oauth_paste_label')"
              data-testid="oauth-paste-input"
            />
            <Button type="submit" size="sm" :disabled="!pasted.trim() || pasting" data-testid="oauth-paste-submit">
              {{ t('import.oauth_paste_submit') }}
            </Button>
          </form>
          <p v-if="pasteError" class="text-xs text-destructive break-words" role="alert">{{ pasteError }}</p>
        </div>
      </details>
    </template>

    <!-- Waiting for the code to be typed on another device -->
    <template v-else-if="pending && login?.mode === 'device'">
      <p>
        {{ pt('device_step') }}
        <a :href="login.verification_uri" target="_blank" rel="noopener noreferrer" class="underline break-all">{{ login.verification_uri }}</a>
      </p>
      <div class="flex flex-wrap items-center gap-3">
        <code class="rounded-md border border-border bg-background px-3 py-1.5 text-lg font-mono tracking-widest select-all" data-testid="ms-user-code">{{ login.user_code }}</code>
        <Button size="sm" variant="outline" @click="copyCode">{{ pt('copy_code') }}</Button>
        <button type="button" class="text-xs underline text-muted-foreground hover:text-foreground" @click="cancel">
          {{ t('import.cancel') }}
        </button>
      </div>
      <p class="text-xs text-muted-foreground">{{ pt('device_wait') }}</p>
    </template>

    <!-- Not signed in -->
    <template v-else>
      <p v-if="failed" class="text-destructive break-words" role="alert">
        {{ pt('failed') }} <span class="text-xs text-muted-foreground">{{ login?.error }}</span>
      </p>
      <p v-if="startError" class="text-destructive break-words" role="alert">{{ startError }}</p>
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <Button size="sm" :disabled="starting" data-testid="oauth-signin-browser" @click="start('browser')">
          {{ pt('sign_in') }}
        </Button>
        <button
          v-if="device"
          type="button"
          class="text-xs underline text-muted-foreground hover:text-foreground"
          :disabled="starting"
          :title="pt('use_code_hint')"
          @click="start('device')"
        >
          {{ pt('use_code') }}
        </button>
        <button
          v-if="redo && stored"
          type="button"
          class="text-xs underline text-muted-foreground hover:text-foreground"
          @click="redo = false"
        >
          {{ t('import.cancel') }}
        </button>
      </div>
      <p class="text-xs text-muted-foreground">{{ pt('privacy') }}</p>
    </template>
  </div>
</template>
