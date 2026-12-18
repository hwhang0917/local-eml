<script setup lang="ts">
import { ref, computed, nextTick, onMounted, onUnmounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { cn, desktopOnlyClass, fieldClass, segmentClass } from '@/lib/utils'
import { formatBytes } from '@/lib/format'
import { useImports } from '@/composables/useImports'
import { useSession } from '@/composables/useSession'
import { useNewMailNotifier } from '@/composables/useNewMailNotifier'
import NotifyHelp from '@/components/NotifyHelp.vue'
import { onMailSignal } from '@/composables/useMailEvents'
import { toast } from 'vue-sonner'
import { api } from '@/lib/api'
import type { IMAPAuth, IMAPFolder, IMAPImportConfig, IMAPProfile, IMAPRevokeResult, OAuthInfo, OAuthLogin, OAuthProvider } from '@/lib/api'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import PromptDialog from '@/components/ui/PromptDialog.vue'
import S3FormCard from '@/components/S3FormCard.vue'
import NeedsNetwork from '@/components/NeedsNetwork.vue'
import JobRunCard from '@/components/JobRunCard.vue'
import DesktopOnlyNote from '@/components/DesktopOnlyNote.vue'
import ImapProfileCard from '@/components/ImapProfileCard.vue'
import ImapFolderPicker from '@/components/ImapFolderPicker.vue'
import NewProfileCard from '@/components/NewProfileCard.vue'
import OAuthSignIn from '@/components/OAuthSignIn.vue'
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from '@/components/ui/select'

const IMAP_DEFAULT_PORT = 993
const IMAP_DEFAULT_FOLDER = 'INBOX'

// Seconds. Mirrors what the server accepts; 0 turns background sync off.
const SYNC_INTERVALS_S = [0, 60, 300, 600, 1800, 3600]
// Also the server default, so the help text never renders blank before the
// fetch corrects it.
const DEFAULT_SYNC_INTERVAL_S = 600

const { t } = useI18n()
const { isDemo } = useSession()
const { importRuns, clearFinished, importActive, startImport, startS3Import, startImapImport } = useImports()
const finishedImportCount = computed(() => importRuns.value.filter((r) => r.done).length)

// Mail accounts have a tab each: IMAP (any server, with a password),
// Outlook (Microsoft sign-in) and Gmail (Google sign-in, experimental).
type Provider = 'local' | 's3' | 'imap' | OAuthProvider
const provider = ref<Provider>('local')
const route = useRoute()
const router = useRouter()

// --- local upload ---
const stagedFiles = ref<File[]>([])
const dragOver = ref(false)
const fileInput = ref<HTMLInputElement | null>(null)
const dirInput = ref<HTMLInputElement | null>(null)

const stagedTotal = computed(() =>
  stagedFiles.value.reduce((s, f) => s + f.size, 0),
)

const stagedSummary = computed(() => {
  const total = formatBytes(stagedTotal.value)
  return stagedFiles.value.length === 1
    ? t('import.confirm_summary_one', { total })
    : t('import.confirm_summary_many', { count: stagedFiles.value.length, total })
})

function stageFiles(files: File[]) {
  if (files.length === 0) return
  stagedFiles.value = files
}

function clearStaged() {
  stagedFiles.value = []
}

async function confirmUpload() {
  if (stagedFiles.value.length === 0) return
  const files = stagedFiles.value
  stagedFiles.value = []
  await startImport(files)
}

function onDrop(e: DragEvent) {
  e.preventDefault()
  dragOver.value = false
  const files = e.dataTransfer?.files
  if (!files) return
  stageFiles(Array.from(files))
}

function onFilePicked(e: Event) {
  const input = e.target as HTMLInputElement
  if (!input.files) return
  stageFiles(Array.from(input.files))
  input.value = ''
}

const dropzoneClass = computed(() =>
  cn(
    'border-2 border-dashed text-center p-6 sm:p-12 transition-colors',
    dragOver.value ? 'border-primary bg-accent/50' : 'border-border',
  ),
)

// --- IMAP provider ---
function emptyImap(): IMAPImportConfig {
  return { host: '', port: IMAP_DEFAULT_PORT, username: '', password: '' }
}

// --- Microsoft / Google sign-in ---
// A Microsoft mailbox (Outlook.com, Hotmail, Microsoft 365) or a Google one
// (Gmail; an experiment until Google verifies the app) signs in on the
// provider's page instead of with a password, and is always read from the
// provider's own server.
const imapAuth = ref<IMAPAuth>('password')
const oauthLogin = ref<OAuthLogin | null>(null)
const oauthInfos = ref<Record<OAuthProvider, OAuthInfo>>({
  microsoft: { enabled: true, configured: false, device: true, host: 'outlook.office365.com', port: 993 },
  google: { enabled: false, configured: false, device: false, host: 'imap.gmail.com', port: 993 },
})
// The provider the form signs in with, or null for a password.
const oauthProvider = computed<OAuthProvider | null>(() => (imapAuth.value === 'password' ? null : imapAuth.value))
const isOAuth = computed(() => oauthProvider.value !== null)
const oauthInfo = computed(() => (oauthProvider.value ? oauthInfos.value[oauthProvider.value] : null))
// The Gmail tab shows only when this build turns the experiment on, or
// when a saved profile already uses Google.
const googleOffered = computed(
  () => oauthInfos.value.google.enabled === true || imapProfiles.value.some((p) => p.auth === 'google'),
)
// How the open tab signs in, and its saved profiles.
const tabAuth = computed<IMAPAuth>(() =>
  provider.value === 'microsoft' || provider.value === 'google' ? provider.value : 'password',
)
const tabProfiles = computed(() => imapProfiles.value.filter((p) => (p.auth || 'password') === tabAuth.value))
const tabActiveSyncCount = computed(() => tabProfiles.value.filter((p) => p.sync_enabled).length)
const mailTitle = computed(() =>
  provider.value === 'microsoft'
    ? t('import.outlook_title')
    : provider.value === 'google'
      ? t('import.gmail_title')
      : t('import.imap_title'),
)
const oauthSignedIn = computed(() => oauthLogin.value?.status === 'done')
// The selected account keeps a sign-in with the form's provider, so it can
// import (and sync) without signing in again.
const oauthStored = computed(() => {
  const p = activeImapProfile.value
  return !!p && p.auth === imapAuth.value && isOAuth.value && p.has_password
})
// What the form can sign in with right now.
const imapHasCredential = computed(() =>
  isOAuth.value
    ? oauthSignedIn.value || oauthStored.value
    : imapForm.value.password.length > 0 || !!activeImapProfile.value?.has_password,
)

async function loadOAuthInfo() {
  for (const p of ['microsoft', 'google'] as const) {
    try {
      const info = await api.oauthInfo(p)
      // Servers older than Google sign-in only know Microsoft, which they
      // always offer.
      oauthInfos.value[p] = { ...info, enabled: info.enabled ?? true, device: info.device ?? p === 'microsoft' }
    } catch {
      // Older server: Microsoft stays, sign-in reports it isn't set up;
      // Google stays hidden.
    }
  }
}

// The account picked on the provider's page becomes the username, so the
// form needs nothing typed. A username typed under Advanced (a shared
// mailbox) or kept by a saved profile stays; one filled by an earlier
// sign-in follows the new one.
let oauthAutoUsername = ''
watch(
  () => oauthLogin.value?.email,
  (email) => {
    if (!email) return
    const cur = imapForm.value.username.trim()
    if (!cur || cur === oauthAutoUsername) imapForm.value.username = email
    oauthAutoUsername = email
  },
)

// The sign-in fields of a request: a password, or the provider sign-in.
function imapCredentials() {
  const prov = oauthProvider.value
  if (!prov) return { auth: 'password' as const, password: imapForm.value.password }
  return {
    auth: prov,
    password: '',
    host: oauthInfos.value[prov].host,
    port: oauthInfos.value[prov].port,
    oauth_login: oauthSignedIn.value ? oauthLogin.value!.id : undefined,
  }
}

// --- IMAP folders ---
// A saved account's folders (or INBOX) until Scan fetches the server's list;
// then checkboxes. Either way the server checks every name before importing.
const imapFolderText = ref('')
const imapFolderList = ref<IMAPFolder[] | null>(null)
const imapChecked = ref<string[]>([])
const imapMissing = ref<string[]>([])
const imapScanning = ref(false)

function splitFolders(text: string): string[] {
  return [...new Set(text.split(',').map((s) => s.trim()).filter(Boolean))]
}

const imapFolders = computed(() =>
  imapFolderList.value ? imapChecked.value : splitFolders(imapFolderText.value),
)

// Matches the names a profile asks for against the server's list the way
// the server does: exactly, else ignoring case when only one fits.
function showFolderList(known: IMAPFolder[], wanted: string[]) {
  const checked = new Set<string>()
  const missing: string[] = []
  for (const w of wanted) {
    const exact = known.find((f) => f.name === w)
    const loose = known.filter((f) => f.name.toLowerCase() === w.toLowerCase())
    const hit = exact ?? (loose.length === 1 ? loose[0] : undefined)
    if (hit) checked.add(hit.name)
    else missing.push(w)
  }
  imapFolderList.value = known
  imapChecked.value = known.map((f) => f.name).filter((n) => checked.has(n))
  imapMissing.value = missing
}

const canScanImap = computed(
  () =>
    imapForm.value.host.trim().length > 0 &&
    imapForm.value.username.trim().length > 0 &&
    imapHasCredential.value,
)

// Signing in is all the Outlook and Gmail forms ask for, so once it
// finishes the signed-in address goes in and the folder list is fetched
// right away.
watch(oauthSignedIn, (done) => {
  if (!done || !isOAuth.value) return
  if (oauthLogin.value?.email) imapForm.value.username = oauthLogin.value.email
  void scanImapFolders()
})

async function scanImapFolders() {
  if (!canScanImap.value) return
  imapScanning.value = true
  try {
    const { folders } = await api.listIMAPFolders({
      profile_id: selectedImapProfileId.value ?? undefined,
      host: imapForm.value.host.trim(),
      port: imapForm.value.port || undefined,
      username: imapForm.value.username.trim(),
      ...imapCredentials(),
    })
    const wanted = [...imapFolders.value, ...imapMissing.value]
    showFolderList(folders, wanted.length ? wanted : [IMAP_DEFAULT_FOLDER])
    if (selectedImapProfileId.value != null) void refreshImapProfilesQuietly()
  } catch (e) {
    toast.error(t('import.imap_folders_scan_error'), { description: String(e) })
  } finally {
    imapScanning.value = false
  }
}

const imapForm = ref<IMAPImportConfig>(emptyImap())
const imapConfirming = ref(false)
// Profile ids with a sync-flag save or a "Sync now" request in flight.
const imapToggling = ref(new Set<number>())
const imapSyncing = ref(new Set<number>())

const imapValid = computed(
  () =>
    imapForm.value.host.trim().length > 0 &&
    imapForm.value.username.trim().length > 0 &&
    (isOAuth.value ? imapHasCredential.value : imapForm.value.password.length > 0) &&
    !(imapFolderList.value && imapChecked.value.length === 0),
)

// --- IMAP profiles ---
const imapProfiles = ref<IMAPProfile[]>([])
const selectedImapProfileId = ref<number | null>(null)
const imapDeleteConfirmOpen = ref(false)
// Turning sync off drops the stored password, so it is confirmed first.
const imapSyncOffTarget = ref<IMAPProfile | null>(null)
const imapSyncOffOpen = computed({
  get: () => imapSyncOffTarget.value != null,
  set: (open: boolean) => {
    if (!open) imapSyncOffTarget.value = null
  },
})


const activeImapProfile = computed(() =>
  imapProfiles.value.find((p) => p.id === selectedImapProfileId.value) ?? null,
)

// Where people remove Local Eml's access on the provider's side.
const GOOGLE_PERMISSIONS_URL = 'https://myaccount.google.com/permissions'
const MS_PERSONAL_CONSENT_URL = 'https://account.live.com/consent/Manage'
const MS_WORK_APPS_URL = 'https://myapps.microsoft.com'

// Google's revoke ends Local Eml's access to the whole Google account, so it
// isn't offered while another saved account signs in as the same login.
const imapDeleteSharedLogin = computed(() => {
  const p = activeImapProfile.value
  if (!p || p.auth !== 'google') return false
  const user = p.username.toLowerCase()
  return imapProfiles.value.some(
    (o) => o.id !== p.id && o.auth === p.auth && o.username.toLowerCase() === user,
  )
})
const imapDeleteRevokeOffered = computed(
  () =>
    activeImapProfile.value?.auth === 'google' &&
    activeImapProfile.value.has_password &&
    !imapDeleteSharedLogin.value,
)
const imapDeleteRevoke = ref(true)
watch(imapDeleteConfirmOpen, (open) => {
  if (open) imapDeleteRevoke.value = true
})

const canSaveImapProfile = computed(
  () =>
    imapForm.value.host.trim().length > 0 &&
    imapForm.value.username.trim().length > 0,
)

async function loadImapProfiles() {
  try {
    imapProfiles.value = await api.listIMAPProfiles()
  } catch (e) {
    toast.error(t('import.imap_profile_load_error'), { description: String(e) })
  }
}

// --- new-mail notifications ---
const notifier = useNewMailNotifier()
const notifyBusy = ref(false)

async function onNotifyToggle(e: Event) {
  const input = e.target as HTMLInputElement
  const want = input.checked
  // The box shows the real state, which only changes once the browser answers.
  input.checked = notifier.active.value
  notifyBusy.value = true
  try {
    const res = await notifier.setEnabled(want)
    if (res === 'denied') toast.warning(t('import.notify_denied_toast'))
    else if (res === 'unsupported') toast.warning(t('import.notify_unsupported'))
  } finally {
    notifyBusy.value = false
  }
}

// --- IMAP background poll interval ---
const syncIntervalSeconds = ref<number>(DEFAULT_SYNC_INTERVAL_S)

function intervalLabel(s: number): string {
  if (s === 0) return t('import.sync_interval_off')
  return s % 3600 === 0
    ? t('import.sync_interval_hours', { n: s / 3600 }, s / 3600)
    : t('import.sync_interval_minutes', { n: Math.round(s / 60) }, Math.round(s / 60))
}

const syncIntervalChoices = computed(() =>
  SYNC_INTERVALS_S.map((value) => ({ value, label: intervalLabel(value) })),
)
// An interval set via env var to something off-menu is still stated exactly.
const syncIntervalLabel = computed(() => intervalLabel(syncIntervalSeconds.value))

// For a profile with background sync on: which of the picked folders arrive
// instantly (INBOX, when the server can push) and which on the interval.
const imapSyncNote = computed(() => {
  const p = activeImapProfile.value
  if (!p?.sync_enabled) return undefined
  const picked = imapFolders.value.length ? imapFolders.value : [IMAP_DEFAULT_FOLDER]
  const others = picked.filter((f) => f.toLowerCase() !== 'inbox').length
  const inbox = others < picked.length
  if (syncIntervalSeconds.value <= 0) return undefined
  if (!inbox) return t('import.imap_folders_sync_no_inbox', { interval: syncIntervalLabel.value })
  if (others === 0) return undefined
  return t('import.imap_folders_sync_note', { n: others, interval: syncIntervalLabel.value })
})

async function loadSyncInterval() {
  try {
    syncIntervalSeconds.value = (await api.getIMAPSyncInterval()).seconds
  } catch {
    // control simply shows nothing selected; saving still surfaces its error
  }
}

async function setSyncInterval(v: string | undefined) {
  if (v == null) return
  const seconds = Number(v)
  const prev = syncIntervalSeconds.value
  syncIntervalSeconds.value = seconds
  try {
    await api.setIMAPSyncInterval(seconds)
  } catch (e) {
    syncIntervalSeconds.value = prev
    toast.error(t('import.sync_interval_error'), { description: String(e) })
  }
}

onMounted(async () => {
  void loadOAuthInfo()
  loadSyncInterval()
  await loadImapProfiles()
  openFromLink()
})

// Other pages link here as /import?tab=imap|outlook|gmail|s3, with
// &account=<id> to open one saved account (the folder menu does, for an
// account whose folders can't be removed).
const TAB_LINKS: Record<string, Provider> = { imap: 'imap', outlook: 'microsoft', gmail: 'google', s3: 's3', local: 'local' }
function openFromLink() {
  const tab = TAB_LINKS[String(route.query.tab ?? '')]
  if (!tab) return
  provider.value = tab
  const id = Number(route.query.account)
  const p = imapProfiles.value.find((x) => x.id === id)
  if (p) void nextTick(() => selectImapProfile(p))
}

// The cards show live state the server changes on its own: the push
// connection comes up a moment after sync is switched on, and each sync moves
// "synced …". Re-read the list quietly when mail arrives, and every few
// seconds while a push connection is still settling.
const SETTLING_POLL_MS = 5_000
async function refreshImapProfilesQuietly() {
  try {
    imapProfiles.value = await api.listIMAPProfiles()
  } catch {
    /* the cards keep their last state */
  }
}
const settling = computed(() =>
  imapProfiles.value.some(
    (p) => p.sync_enabled && p.has_password && syncIntervalSeconds.value > 0
      && (p.push == null || p.push === 'connecting' || p.push === 'retrying'),
  ),
)
const settleTimer = window.setInterval(() => {
  if (settling.value) void refreshImapProfilesQuietly()
}, SETTLING_POLL_MS)
const stopMailSignal = onMailSignal(() => void refreshImapProfilesQuietly())
onUnmounted(() => {
  window.clearInterval(settleTimer)
  stopMailSignal()
})

function applyImapProfile(p: IMAPProfile | null) {
  imapFolderText.value = p?.folders.join(', ') ?? ''
  imapFolderList.value = null
  imapChecked.value = []
  imapMissing.value = []
  oauthLogin.value = null
  oauthAutoUsername = ''
  imapAuth.value = p?.auth ?? tabAuth.value
  if (!p) {
    imapForm.value = emptyImap()
    // A Microsoft or Google mailbox is always read from its own server.
    const prov = oauthProvider.value
    if (prov) {
      imapForm.value.host = oauthInfos.value[prov].host
      imapForm.value.port = oauthInfos.value[prov].port
    }
    return
  }
  imapForm.value = {
    host: p.host,
    port: p.port ?? IMAP_DEFAULT_PORT,
    username: p.username,
    password: '',
  }
  // A profile whose server was scanned (by Scan, an import, or once in the
  // background after upgrading) opens straight on the checkboxes.
  if (p.known_folders?.length) {
    showFolderList(p.known_folders, p.folders.length ? p.folders : [IMAP_DEFAULT_FOLDER])
  }
}

function selectImapProfile(p: IMAPProfile | null) {
  selectedImapProfileId.value = p?.id ?? null
  applyImapProfile(p)
}

// Switching between the mail tabs starts a new profile unless the selected
// one belongs to the tab.
watch(provider, (v) => {
  if (v !== 'imap' && v !== 'microsoft' && v !== 'google') return
  const p = activeImapProfile.value
  if (p && (p.auth || 'password') === tabAuth.value) return
  // Outlook and Gmail open on the first saved account, which is usually the
  // only one and already signed in, instead of a fresh sign-in.
  const first = v !== 'imap' ? tabProfiles.value[0] : undefined
  selectImapProfile(first ?? null)
})

// The open tab and account live in the address (?tab=…&account=…), so a
// refresh comes back to the same place.
const TAB_NAMES: Partial<Record<Provider, string>> = { s3: 's3', imap: 'imap', microsoft: 'outlook', google: 'gmail' }
watch([provider, selectedImapProfileId], ([v, id]) => {
  const tab = TAB_NAMES[v]
  const mail = v === 'imap' || v === 'microsoft' || v === 'google'
  // Always replace: comparing with route.query would read it before an
  // earlier replace has landed, and drop this one.
  void router.replace({ query: { ...route.query, tab: tab ?? undefined, account: mail && id != null ? String(id) : undefined } })
})
// The info arrives after the page opens: fill in an empty Outlook or Gmail
// form's server then.
watch(oauthInfos, () => {
  if (!activeImapProfile.value && oauthProvider.value) applyImapProfile(null)
}, { deep: true })

function onImapSyncToggle(p: IMAPProfile, enabled: boolean) {
  if (enabled) void setImapSync(p, true)
  else imapSyncOffTarget.value = p
}

function confirmImapSyncOff() {
  const p = imapSyncOffTarget.value
  imapSyncOffTarget.value = null
  if (p) void setImapSync(p, false)
}

// Saves the profile as stored, with only the sync flag changed, so edits
// sitting unsaved in the form below are not swept along.
async function setImapSync(p: IMAPProfile, enabled: boolean) {
  imapToggling.value.add(p.id)
  try {
    await api.saveIMAPProfile({
      name: p.name,
      host: p.host,
      port: p.port,
      username: p.username,
      folders: p.folders,
      auth: p.auth,
      sync_enabled: enabled,
    })
    await loadImapProfiles()
    toast.success(t(enabled ? 'import.imap_sync_on_toast' : 'import.imap_sync_off_toast', { name: p.name }))
  } catch (e) {
    toast.error(t('import.imap_profile_save_error'), { description: String(e) })
  } finally {
    imapToggling.value.delete(p.id)
  }
}

// A new profile is named in a modal first; the loaded one keeps its name.
const imapNameDialogOpen = ref(false)
const imapSaving = ref(false)
const imapSuggestedName = computed(() => {
  const user = imapForm.value.username.trim()
  const host = imapForm.value.host.trim()
  return user && host ? `${user}@${host}` : user || host
})

async function saveImapProfile() {
  const existing = activeImapProfile.value
  if (!existing) {
    imapNameDialogOpen.value = true
    return
  }
  await persistImapProfile(existing.name)
}

async function saveImapProfileAs(name: string) {
  if (await persistImapProfile(name)) imapNameDialogOpen.value = false
}

async function persistImapProfile(name: string): Promise<boolean> {
  const existing = activeImapProfile.value
  imapSaving.value = true
  try {
    const saved = await api.saveIMAPProfile({
      name,
      host: imapForm.value.host.trim(),
      port: imapForm.value.port || undefined,
      username: imapForm.value.username.trim(),
      folders: imapFolders.value,
      auth: imapAuth.value,
      // With sync on, a fresh sign-in is kept for background sync.
      oauth_login: isOAuth.value && oauthSignedIn.value ? oauthLogin.value!.id : undefined,
      // The card's switch owns this flag; a form save keeps whatever it is.
      sync_enabled: existing?.sync_enabled ?? false,
    })
    await loadImapProfiles()
    selectedImapProfileId.value = saved.id
    return true
  } catch (e) {
    toast.error(t('import.imap_profile_save_error'), { description: String(e) })
    return false
  } finally {
    imapSaving.value = false
  }
}

async function syncImapNow(p: IMAPProfile) {
  imapSyncing.value.add(p.id)
  try {
    await api.syncIMAPProfile(p.id)
    toast.success(t('import.imap_sync_started'))
  } catch (e) {
    toast.error(t('import.imap_sync_error'), { description: String(e) })
  } finally {
    imapSyncing.value.delete(p.id)
    await loadImapProfiles()
  }
}

async function deleteImapProfile() {
  const p = activeImapProfile.value
  if (!p) return
  try {
    if (imapDeleteRevokeOffered.value && imapDeleteRevoke.value) {
      const res = await api.deleteIMAPProfileAndRevoke(p.id)
      reportRevoke(res.revoke, res.error)
    } else {
      await api.deleteIMAPProfile(p.id)
    }
    selectedImapProfileId.value = null
    applyImapProfile(null)
    await loadImapProfiles()
  } catch (e) {
    toast.error(t('import.imap_profile_delete_error'), { description: String(e) })
  }
}

// The account is gone either way; say whether Google's side went with it.
function reportRevoke(result: IMAPRevokeResult['revoke'], error?: string) {
  const openGoogle = {
    label: t('import.imap_revoke_open_google'),
    onClick: () => window.open(GOOGLE_PERMISSIONS_URL, '_blank', 'noopener,noreferrer'),
  }
  if (result === 'revoked') {
    toast.success(t('import.imap_revoke_done'))
  } else if (result === 'failed') {
    toast.warning(t('import.imap_revoke_failed'), {
      description: [t('import.imap_revoke_failed_body'), error].filter(Boolean).join('\n'),
      action: openGoogle,
      duration: 15000,
    })
  } else if (result === 'shared' || result === 'no_token') {
    toast.info(t('import.imap_revoke_skipped'), { action: openGoogle, duration: 15000 })
  }
}

function reviewImap() {
  if (imapValid.value) imapConfirming.value = true
}

function cancelImap() {
  imapConfirming.value = false
}

async function confirmImap() {
  const cfg: IMAPImportConfig = {
    profile_id: selectedImapProfileId.value ?? undefined,
    host: imapForm.value.host.trim(),
    username: imapForm.value.username.trim(),
    port: imapForm.value.port || undefined,
    folders: imapFolders.value,
    ...imapCredentials(),
  }
  imapConfirming.value = false
  await startImapImport(cfg)
}
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <div class="inline-flex max-w-full flex-wrap gap-1 p-1 rounded-lg bg-muted">
        <button :class="segmentClass(provider === 'local')" :aria-pressed="provider === 'local'" @click="provider = 'local'">
          {{ t('import.provider_local') }}
        </button>
        <!-- In the browser versions these stay visible but greyed out, with a
             note that they need the desktop app. -->
        <button
          :class="[segmentClass(provider === 's3'), isDemo && desktopOnlyClass]"
          :aria-pressed="provider === 's3'"
          :aria-disabled="isDemo || undefined"
          :title="isDemo ? t('app.desktop_only_hint') : undefined"
          @click="!isDemo && (provider = 's3')"
        >
          {{ t('import.provider_s3') }}
        </button>
        <button
          :class="[segmentClass(provider === 'imap'), isDemo && desktopOnlyClass]"
          :aria-pressed="provider === 'imap'"
          :aria-disabled="isDemo || undefined"
          :title="isDemo ? t('app.desktop_only_hint') : undefined"
          @click="!isDemo && (provider = 'imap')"
        >
          {{ t('import.provider_imap') }}
        </button>
        <button
          :class="[segmentClass(provider === 'microsoft'), isDemo && desktopOnlyClass]"
          :aria-pressed="provider === 'microsoft'"
          :aria-disabled="isDemo || undefined"
          :title="isDemo ? t('app.desktop_only_hint') : undefined"
          data-testid="provider-outlook"
          @click="!isDemo && (provider = 'microsoft')"
        >
          {{ t('import.provider_outlook') }}
        </button>
        <button
          v-if="googleOffered"
          :class="[segmentClass(provider === 'google'), isDemo && desktopOnlyClass]"
          :aria-pressed="provider === 'google'"
          :aria-disabled="isDemo || undefined"
          :title="isDemo ? t('app.desktop_only_hint') : undefined"
          data-testid="provider-gmail"
          @click="!isDemo && (provider = 'google')"
        >
          {{ t('import.provider_gmail') }}
          <span class="ml-1.5 inline-flex items-center rounded-full bg-amber-100 px-2 py-px text-[11px] font-medium leading-4 text-amber-800 dark:bg-amber-900/70 dark:text-amber-100">{{ t('import.experimental') }}</span>
        </button>
      </div>
      <DesktopOnlyNote v-if="isDemo" />
    </div>

    <!-- LOCAL provider -->
    <template v-if="provider === 'local'">
      <Card
        v-if="stagedFiles.length === 0"
        :class="dropzoneClass"
        @dragover.prevent="dragOver = true"
        @dragenter.prevent="dragOver = true"
        @dragleave="dragOver = false"
        @drop="onDrop"
      >
        <p class="text-lg mb-2">{{ t('import.drop') }}</p>
        <p class="text-sm text-muted-foreground mb-4">{{ t('import.dedup_note') }}</p>
        <div class="flex flex-wrap justify-center gap-2">
          <Button variant="outline" @click="fileInput?.click()">{{ t('import.choose_files') }}</Button>
          <Button variant="outline" @click="dirInput?.click()">{{ t('import.choose_folder') }}</Button>
          <input ref="fileInput" type="file" multiple accept=".eml,.zip,.mbox,.pst" class="hidden" @change="onFilePicked" />
          <input
            ref="dirInput"
            type="file"
            multiple
            class="hidden"
            @change="onFilePicked"
            v-bind="{ webkitdirectory: true, directory: true } as any"
          />
        </div>
      </Card>

      <Card v-else class="p-6">
        <div class="flex items-start justify-between gap-4 mb-4">
          <div>
            <h3 class="text-lg font-semibold mb-1">{{ t('import.confirm_title') }}</h3>
            <p class="text-sm text-muted-foreground">{{ stagedSummary }}</p>
          </div>
          <div class="flex gap-2 shrink-0">
            <Button variant="outline" @click="clearStaged">{{ t('import.cancel') }}</Button>
            <Button :disabled="importActive" @click="confirmUpload">{{ importActive ? t('import.busy') : t('import.confirm') }}</Button>
          </div>
        </div>
        <ul class="text-xs font-mono space-y-1 max-h-56 overflow-auto border border-hairline rounded-sm p-3 bg-muted/30">
          <li v-for="(f, i) in stagedFiles" :key="i" class="flex justify-between gap-3">
            <span class="truncate" :title="f.name">{{ f.name }}</span>
            <span class="text-muted-foreground shrink-0">{{ formatBytes(f.size) }}</span>
          </li>
        </ul>
      </Card>
    </template>

    <!-- S3 provider -->
    <NeedsNetwork v-else-if="provider === 's3'">
      <S3FormCard
        title-key="import.s3_title"
        confirm-title-key="import.confirm_title"
        confirm-hint-key="import.s3_confirm_hint"
        start-key="import.confirm"
        next-key="import.s3_next"
        save-hint-key="import.s3_save_hint"
        busy-key="import.busy"
        :busy="importActive"
        :start="startS3Import"
      />
    </NeedsNetwork>

    <!-- IMAP provider -->
    <NeedsNetwork v-else>
      <Card v-if="imapConfirming" class="p-6">
        <div class="flex items-start justify-between gap-4 mb-4">
          <div>
            <h3 class="text-lg font-semibold mb-1">{{ t('import.confirm_title') }}</h3>
            <p class="text-sm text-muted-foreground">{{ t('import.imap_confirm_hint') }}</p>
          </div>
          <div class="flex gap-2 shrink-0">
            <Button variant="outline" @click="cancelImap">{{ t('import.cancel') }}</Button>
            <Button :disabled="importActive" @click="confirmImap">{{ importActive ? t('import.busy') : t('import.confirm') }}</Button>
          </div>
        </div>
        <dl class="text-sm space-y-2">
          <div class="flex gap-3">
            <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.imap_host') }}</dt>
            <dd class="font-mono">{{ imapForm.host }}</dd>
          </div>
          <div class="flex gap-3">
            <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.imap_username') }}</dt>
            <dd class="font-mono">{{ imapForm.username }}</dd>
          </div>
          <div v-if="oauthProvider" class="flex gap-3">
            <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.imap_auth') }}</dt>
            <dd>{{ t(`import.imap_auth_${oauthProvider}`) }}</dd>
          </div>
          <div class="flex gap-3">
            <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.imap_folders') }}</dt>
            <dd class="font-mono break-all">{{ imapFolders.length ? imapFolders.join(', ') : IMAP_DEFAULT_FOLDER }}</dd>
          </div>
          <div class="flex gap-3">
            <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.imap_port') }}</dt>
            <dd class="font-mono">{{ imapForm.port || IMAP_DEFAULT_PORT }}</dd>
          </div>
        </dl>
      </Card>

      <Card v-else class="p-6 space-y-4">
        <div>
          <h3 class="text-lg font-semibold mb-1">{{ mailTitle }}</h3>
          <p class="text-sm text-muted-foreground">
            {{ oauthProvider ? t(`import.imap_auth_${oauthProvider}_hint`) : `${t('import.imap_hint')} ${t('import.imap_auth_password_hint')}` }}
          </p>
        </div>

        <section class="space-y-2" :aria-label="t('import.imap_profiles_title')">
          <div class="flex items-baseline justify-between gap-3">
            <h4 class="text-sm font-medium">{{ t('import.imap_profiles_title') }}</h4>
            <span v-if="tabProfiles.length" class="text-xs text-muted-foreground">
              {{ t('import.imap_profiles_active', { n: tabActiveSyncCount, total: tabProfiles.length }) }}
            </span>
          </div>
          <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            <ImapProfileCard
              v-for="p in tabProfiles"
              :key="p.id"
              :profile="p"
              :selected="p.id === selectedImapProfileId"
              :toggling="imapToggling.has(p.id)"
              :syncing="imapSyncing.has(p.id)"
              @select="selectImapProfile(p)"
              @toggle-sync="(v) => onImapSyncToggle(p, v)"
              @sync-now="syncImapNow(p)"
            />
            <NewProfileCard
              :selected="selectedImapProfileId == null"
              :label="t('import.imap_profile_new_card')"
              @select="selectImapProfile(null)"
            />
          </div>
          <ConfirmDialog
            v-model:open="imapSyncOffOpen"
            :title="t('import.imap_sync_off_confirm', { name: imapSyncOffTarget?.name ?? '' })"
            :description="t('import.imap_sync_off_body')"
            :confirm-label="t('import.imap_sync_off_action')"
            :cancel-label="t('import.cancel')"
            @confirm="confirmImapSyncOff"
          />
        </section>

        <div class="rounded-md border border-border bg-muted/30 p-3 space-y-2">
          <div class="text-sm">
            <span class="font-medium">{{ t('import.imap_sync_label') }}</span>
            <span class="block text-xs text-muted-foreground mt-0.5">
              {{ syncIntervalSeconds === 0
                ? t('import.imap_sync_help_off')
                : t('import.imap_sync_help', { interval: syncIntervalLabel }) }}
              {{ t('import.imap_sync_help_cards') }}
            </span>
          </div>
          <div class="flex items-center gap-2">
            <span class="text-xs text-muted-foreground">{{ t('import.sync_interval_label') }}</span>
            <Select
              :model-value="String(syncIntervalSeconds)"
              @update:model-value="(v) => setSyncInterval(v as string)"
            >
              <SelectTrigger class="h-8 w-40 text-xs">
                <SelectValue>{{ syncIntervalLabel }}</SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="c in syncIntervalChoices" :key="c.value" :value="String(c.value)">
                  {{ c.label }}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>
          <label class="flex items-start gap-2 cursor-pointer pt-1">
            <input
              type="checkbox"
              class="mt-0.5"
              :checked="notifier.active.value"
              :disabled="notifyBusy || notifier.permission.value === 'unsupported'"
              data-testid="notify-new-mail"
              @change="onNotifyToggle"
            />
            <span class="text-sm">
              {{ t('import.notify_label') }}<NotifyHelp />
              <span class="block text-xs text-muted-foreground mt-0.5">{{ t('import.notify_help') }}</span>
              <span
                v-if="notifier.permission.value === 'denied'"
                class="block text-xs text-amber-600 mt-0.5"
                role="status"
              >{{ t('import.notify_blocked') }}</span>
              <span
                v-else-if="notifier.permission.value === 'unsupported'"
                class="block text-xs text-amber-600 mt-0.5"
                role="status"
              >{{ t('import.notify_unsupported') }}</span>
            </span>
          </label>
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <template v-if="!oauthProvider || !oauthInfo">
            <label class="space-y-1">
              <span class="text-sm">{{ t('import.imap_host') }} *</span>
              <input v-model="imapForm.host" :class="fieldClass" placeholder="imap.example.com" autocomplete="off" />
            </label>
            <label class="space-y-1">
              <span class="text-sm">{{ t('import.imap_port') }}</span>
              <input v-model.number="imapForm.port" type="number" :class="fieldClass" :placeholder="String(IMAP_DEFAULT_PORT)" autocomplete="off" />
            </label>
            <label class="space-y-1">
              <span class="text-sm">{{ t('import.imap_username') }} *</span>
              <input v-model="imapForm.username" :class="fieldClass" autocomplete="off" />
            </label>
            <label class="space-y-1">
              <span class="text-sm">{{ t('import.imap_password') }} *</span>
              <input v-model="imapForm.password" type="password" :class="fieldClass" autocomplete="off" />
            </label>
          </template>
          <template v-else>
            <!-- The address comes from the account picked on the provider's
                 page, so signing in is all the form asks for. -->
            <OAuthSignIn
              :key="oauthProvider"
              v-model="oauthLogin"
              class="sm:col-span-2"
              :provider="oauthProvider"
              :configured="oauthInfo.configured"
              :device="oauthInfo.device"
              :stored="oauthStored"
              :account="imapForm.username.trim() || undefined"
            />
          </template>
          <ImapFolderPicker
            v-model:text="imapFolderText"
            v-model:selected="imapChecked"
            :folders="imapFolderList"
            :missing="imapMissing"
            :can-scan="canScanImap"
            :scanning="imapScanning"
            :note="imapSyncNote"
            :scan-needs="oauthProvider ? t(oauthProvider === 'google' ? 'import.google_scan_needs' : 'import.ms_scan_needs') : undefined"
            @scan="scanImapFolders"
          />
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <Button variant="outline" :disabled="!canSaveImapProfile" @click="saveImapProfile">
            {{ activeImapProfile ? t('import.imap_profile_save') : t('import.imap_profile_save_new') }}
          </Button>
          <PromptDialog
            v-model:open="imapNameDialogOpen"
            :title="t('import.imap_name_title')"
            :description="t('import.imap_name_body')"
            :label="t('import.imap_name_label')"
            :initial-value="imapSuggestedName"
            :confirm-label="t('import.imap_profile_save_new')"
            :cancel-label="t('import.cancel')"
            :busy="imapSaving"
            @submit="saveImapProfileAs"
          />
          <Button v-if="activeImapProfile" variant="outline" @click="imapDeleteConfirmOpen = true">
            {{ t('import.imap_profile_delete') }}
          </Button>
          <ConfirmDialog
            v-model:open="imapDeleteConfirmOpen"
            :title="t('import.imap_profile_delete_confirm', { name: activeImapProfile?.name ?? '' })"
            :description="t('import.profile_delete_body')"
            :confirm-label="t('import.imap_profile_delete')"
            :cancel-label="t('import.cancel')"
            destructive
            @confirm="deleteImapProfile"
          >
            <label
              v-if="imapDeleteRevokeOffered"
              class="mt-4 flex items-start gap-2 cursor-pointer"
              data-testid="imap-delete-revoke"
            >
              <input v-model="imapDeleteRevoke" type="checkbox" class="mt-0.5" />
              <span class="text-sm">
                {{ t('import.imap_delete_revoke_google') }}
                <span class="block text-xs text-muted-foreground mt-0.5">{{ t('import.imap_delete_revoke_google_help') }}</span>
              </span>
            </label>
            <p
              v-else-if="activeImapProfile?.auth === 'google'"
              class="mt-4 text-sm text-muted-foreground"
              data-testid="imap-delete-google-note"
            >
              {{ imapDeleteSharedLogin ? t('import.imap_delete_google_shared') : t('import.imap_delete_google_no_token') }}
              <a :href="GOOGLE_PERMISSIONS_URL" target="_blank" rel="noopener noreferrer" class="underline hover:text-foreground">
                {{ t('import.imap_delete_google_link') }}
              </a>
            </p>
            <p
              v-else-if="activeImapProfile?.auth === 'microsoft'"
              class="mt-4 text-sm text-muted-foreground"
              data-testid="imap-delete-ms-note"
            >
              {{ t('import.imap_delete_ms_note') }}
              <span class="mt-1 flex flex-wrap gap-x-4 gap-y-1">
                <a :href="MS_PERSONAL_CONSENT_URL" target="_blank" rel="noopener noreferrer" class="underline hover:text-foreground">
                  {{ t('import.imap_delete_ms_personal') }}
                </a>
                <a :href="MS_WORK_APPS_URL" target="_blank" rel="noopener noreferrer" class="underline hover:text-foreground">
                  {{ t('import.imap_delete_ms_work') }}
                </a>
              </span>
            </p>
          </ConfirmDialog>
          <Button class="ml-auto" :disabled="!imapValid" data-testid="imap-next" @click="reviewImap">{{ t('import.imap_next') }}</Button>
        </div>
        <p v-if="!activeImapProfile" class="text-xs text-muted-foreground">{{ t('import.imap_save_hint') }}</p>
      </Card>
    </NeedsNetwork>

    <div v-if="finishedImportCount > 1" class="flex justify-end">
      <Button size="sm" variant="ghost" @click="clearFinished('import')">
        {{ t('import.clear_finished', { n: finishedImportCount }) }}
      </Button>
    </div>
    <JobRunCard v-for="run in importRuns" :key="run.id" :run="run" label-key="import.import_label" />
  </div>
</template>
