<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/lib/api'
import type { MicrosoftLogin } from '@/lib/api'
import Button from '@/components/ui/Button.vue'

/**
 * Signs in to a Microsoft account (Outlook.com, Hotmail, Microsoft 365) for
 * IMAP import. The browser way opens Microsoft's page, which sends the
 * browser back to this computer when done; the code way shows a code to
 * type on microsoft.com/devicelogin from any device. v-model holds the
 * sign-in, which the form sends as ms_login once it is done.
 */
const props = defineProps<{
  /** This build has a Microsoft app ID. */
  configured: boolean
  /** The selected profile already keeps a sign-in for background sync. */
  stored: boolean
  /**
   * The mailbox address in the form, if any: it pre-fills Microsoft's page
   * and names the account of a kept sign-in.
   */
  account?: string
}>()
const login = defineModel<MicrosoftLogin | null>({ default: null })

const { t } = useI18n()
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
    const next = await api.microsoftLogin(cur.id)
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
    const l = await api.startMicrosoftLogin(mode, props.account?.trim() || undefined)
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

function cancel() {
  stopPolling()
  const cur = login.value
  login.value = null
  if (cur?.status === 'pending') void api.cancelMicrosoftLogin(cur.id).catch(() => {})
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
  <div class="rounded-md border border-border bg-muted/30 p-3 space-y-2 text-sm" data-testid="ms-signin">
    <p v-if="!configured" class="text-amber-600" role="status">{{ t('import.ms_not_configured') }}</p>

    <!-- Signed in now, or kept from before -->
    <template v-else-if="(done || (stored && !login && !redo)) && !pending">
      <p class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span class="text-emerald-700 dark:text-emerald-400 font-medium">✓</span>
        <span v-if="done && login?.email">{{ t('import.ms_signed_in_as', { email: login.email }) }}</span>
        <span v-else-if="done">{{ t('import.ms_signed_in') }}</span>
        <span v-else-if="account">{{ t('import.ms_signed_in_stored_as', { email: account }) }}</span>
        <span v-else>{{ t('import.ms_signed_in_stored') }}</span>
        <button type="button" class="text-xs underline text-muted-foreground hover:text-foreground" @click="redo = true; login = null">
          {{ t('import.ms_sign_in_again') }}
        </button>
      </p>
    </template>

    <!-- Waiting for the browser -->
    <template v-else-if="pending && login?.mode === 'browser'">
      <p>{{ t('import.ms_waiting_browser') }}</p>
      <div class="flex flex-wrap items-center gap-3">
        <a
          :href="login.auth_url"
          target="_blank"
          rel="noopener noreferrer"
          class="text-xs underline"
        >{{ t('import.ms_open_again') }}</a>
        <button type="button" class="text-xs underline text-muted-foreground hover:text-foreground" @click="cancel">
          {{ t('import.cancel') }}
        </button>
      </div>
    </template>

    <!-- Waiting for the code to be typed on another device -->
    <template v-else-if="pending && login?.mode === 'device'">
      <p>
        {{ t('import.ms_device_step') }}
        <a :href="login.verification_uri" target="_blank" rel="noopener noreferrer" class="underline break-all">{{ login.verification_uri }}</a>
      </p>
      <div class="flex flex-wrap items-center gap-3">
        <code class="rounded-md border border-border bg-background px-3 py-1.5 text-lg font-mono tracking-widest select-all" data-testid="ms-user-code">{{ login.user_code }}</code>
        <Button size="sm" variant="outline" @click="copyCode">{{ t('import.ms_copy_code') }}</Button>
        <button type="button" class="text-xs underline text-muted-foreground hover:text-foreground" @click="cancel">
          {{ t('import.cancel') }}
        </button>
      </div>
      <p class="text-xs text-muted-foreground">{{ t('import.ms_device_wait') }}</p>
    </template>

    <!-- Not signed in -->
    <template v-else>
      <p v-if="failed" class="text-destructive break-words" role="alert">
        {{ t('import.ms_failed') }} <span class="text-xs text-muted-foreground">{{ login?.error }}</span>
      </p>
      <p v-if="startError" class="text-destructive break-words" role="alert">{{ startError }}</p>
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <Button size="sm" :disabled="starting" data-testid="ms-signin-browser" @click="start('browser')">
          {{ t('import.ms_sign_in') }}
        </Button>
        <button
          type="button"
          class="text-xs underline text-muted-foreground hover:text-foreground"
          :disabled="starting"
          @click="start('device')"
        >
          {{ t('import.ms_use_code') }}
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
      <p class="text-xs text-muted-foreground">{{ t('import.ms_privacy') }}</p>
    </template>
  </div>
</template>
