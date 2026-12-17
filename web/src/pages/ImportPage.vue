<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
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
import type { IMAPAuth, IMAPFolder, IMAPImportConfig, IMAPProfile, MicrosoftInfo, MicrosoftLogin } from '@/lib/api'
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
import MicrosoftSignIn from '@/components/MicrosoftSignIn.vue'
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

type Provider = 'local' | 's3' | 'imap'
const provider = ref<Provider>('local')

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

// --- Microsoft sign-in ---
// A Microsoft mailbox (Outlook.com, Hotmail, Microsoft 365) signs in on
// Microsoft's page instead of with a password, and is always read from
// Microsoft's own server.
const imapAuth = ref<IMAPAuth>('password')
const msLogin = ref<MicrosoftLogin | null>(null)
const msInfo = ref<MicrosoftInfo>({ configured: false, host: 'outlook.office365.com', port: 993 })
const isMicrosoft = computed(() => imapAuth.value === 'microsoft')
const msSignedIn = computed(() => msLogin.value?.status === 'done')
// The selected Microsoft profile keeps a sign-in for background sync.
const msStored = computed(() => {
  const p = activeImapProfile.value
  return !!p && p.auth === 'microsoft' && p.sync_enabled && p.has_password
})
// What the form can sign in with right now.
const imapHasCredential = computed(() =>
  isMicrosoft.value
    ? msSignedIn.value || msStored.value
    : imapForm.value.password.length > 0 || !!activeImapProfile.value?.has_password,
)

async function loadMicrosoftInfo() {
  try {
    msInfo.value = await api.microsoftInfo()
  } catch {
    // Older server: the switch stays, sign-in reports it isn't set up.
  }
}

function setImapAuth(a: IMAPAuth) {
  imapAuth.value = a
  if (a === 'microsoft') {
    imapForm.value.host = msInfo.value.host
    imapForm.value.port = msInfo.value.port
  } else if (imapForm.value.host === msInfo.value.host && !activeImapProfile.value) {
    imapForm.value.host = ''
  }
}

// The account picked on Microsoft's page becomes the username, so the form
// needs nothing typed. A username typed under Advanced (a shared mailbox)
// or kept by a saved profile stays; one filled by an earlier sign-in
// follows the new one.
let msAutoUsername = ''
watch(
  () => msLogin.value?.email,
  (email) => {
    if (!email) return
    const cur = imapForm.value.username.trim()
    if (!cur || cur === msAutoUsername) imapForm.value.username = email
    msAutoUsername = email
  },
)

// The sign-in fields of a request: a password, or the Microsoft sign-in.
function imapCredentials() {
  if (!isMicrosoft.value) return { auth: 'password' as const, password: imapForm.value.password }
  return {
    auth: 'microsoft' as const,
    password: '',
    host: msInfo.value.host,
    port: msInfo.value.port,
    ms_login: msSignedIn.value ? msLogin.value!.id : undefined,
  }
}

// --- IMAP folders ---
// Typed names (comma-separated) until Scan fetches the server's list; then
// checkboxes. Either way the server checks every name before importing.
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

function useFolderText() {
  imapFolderText.value = [...imapChecked.value, ...imapMissing.value].join(', ')
  imapFolderList.value = null
  imapMissing.value = []
}

const canScanImap = computed(
  () =>
    imapForm.value.host.trim().length > 0 &&
    imapForm.value.username.trim().length > 0 &&
    imapHasCredential.value,
)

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
    (isMicrosoft.value ? imapHasCredential.value : imapForm.value.password.length > 0) &&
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

const imapActiveSyncCount = computed(() => imapProfiles.value.filter((p) => p.sync_enabled).length)

const activeImapProfile = computed(() =>
  imapProfiles.value.find((p) => p.id === selectedImapProfileId.value) ?? null,
)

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

onMounted(() => {
  loadImapProfiles()
  void loadMicrosoftInfo()
  loadSyncInterval()
})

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
  msLogin.value = null
  msAutoUsername = ''
  imapAuth.value = p?.auth ?? 'password'
  if (!p) {
    imapForm.value = emptyImap()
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
      // With sync on, a fresh Microsoft sign-in is kept for background sync.
      ms_login: isMicrosoft.value && msSignedIn.value ? msLogin.value!.id : undefined,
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
    await api.deleteIMAPProfile(p.id)
    selectedImapProfileId.value = null
    applyImapProfile(null)
    await loadImapProfiles()
  } catch (e) {
    toast.error(t('import.imap_profile_delete_error'), { description: String(e) })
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
          <div v-if="isMicrosoft" class="flex gap-3">
            <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.imap_auth') }}</dt>
            <dd>{{ t('import.imap_auth_microsoft') }}</dd>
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
          <h3 class="text-lg font-semibold mb-1">{{ t('import.imap_title') }}</h3>
          <p class="text-sm text-muted-foreground">{{ t('import.imap_hint') }}</p>
        </div>

        <section class="space-y-2" :aria-label="t('import.imap_profiles_title')">
          <div class="flex items-baseline justify-between gap-3">
            <h4 class="text-sm font-medium">{{ t('import.imap_profiles_title') }}</h4>
            <span v-if="imapProfiles.length" class="text-xs text-muted-foreground">
              {{ t('import.imap_profiles_active', { n: imapActiveSyncCount, total: imapProfiles.length }) }}
            </span>
          </div>
          <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            <ImapProfileCard
              v-for="p in imapProfiles"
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

        <div class="space-y-1.5">
          <span class="block text-sm">{{ t('import.imap_auth') }}</span>
          <div class="inline-flex max-w-full flex-wrap gap-1 p-1 rounded-lg bg-muted" role="group" :aria-label="t('import.imap_auth')">
            <button
              type="button"
              :class="segmentClass(!isMicrosoft)"
              :aria-pressed="!isMicrosoft"
              data-testid="imap-auth-password"
              @click="setImapAuth('password')"
            >
              {{ t('import.imap_auth_password') }}
            </button>
            <button
              type="button"
              :class="segmentClass(isMicrosoft)"
              :aria-pressed="isMicrosoft"
              data-testid="imap-auth-microsoft"
              @click="setImapAuth('microsoft')"
            >
              {{ t('import.imap_auth_microsoft') }}
            </button>
          </div>
          <p class="text-xs text-muted-foreground">
            {{ isMicrosoft ? t('import.imap_auth_microsoft_hint') : t('import.imap_auth_password_hint') }}
          </p>
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <template v-if="!isMicrosoft">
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
            <!-- The address comes from the account picked on Microsoft's
                 page, so signing in is all the form asks for. -->
            <MicrosoftSignIn
              v-model="msLogin"
              class="sm:col-span-2"
              :configured="msInfo.configured"
              :stored="msStored"
              :account="imapForm.username.trim() || undefined"
            />
            <details class="sm:col-span-2" data-testid="ms-advanced">
              <summary class="w-fit cursor-pointer select-none text-sm text-muted-foreground hover:text-foreground">
                {{ t('import.ms_advanced') }}
              </summary>
              <div class="mt-3 grid gap-4 sm:grid-cols-2">
                <label class="space-y-1">
                  <span class="block text-sm">{{ t('import.ms_mailbox') }}</span>
                  <input
                    v-model="imapForm.username"
                    :class="fieldClass"
                    :placeholder="msLogin?.email || 'name@outlook.com'"
                    autocomplete="off"
                    data-testid="ms-mailbox"
                  />
                  <span class="block text-xs text-muted-foreground">{{ t('import.ms_mailbox_hint') }}</span>
                </label>
                <div class="space-y-1">
                  <span class="block text-sm">{{ t('import.imap_host') }}</span>
                  <p class="py-2 text-sm font-mono text-muted-foreground">{{ msInfo.host }}:{{ msInfo.port }}</p>
                </div>
              </div>
            </details>
          </template>
          <ImapFolderPicker
            v-model:text="imapFolderText"
            v-model:selected="imapChecked"
            :folders="imapFolderList"
            :missing="imapMissing"
            :can-scan="canScanImap"
            :scanning="imapScanning"
            :note="imapSyncNote"
            :scan-needs="isMicrosoft ? t('import.ms_scan_needs') : undefined"
            @scan="scanImapFolders"
            @use-text="useFolderText"
          />
        </div>

        <div class="flex items-center gap-2">
          <Button variant="outline" :disabled="!canSaveImapProfile" @click="saveImapProfile">
            {{ activeImapProfile ? t('import.imap_profile_save') : t('import.imap_profile_save_new') }}
          </Button>
          <PromptDialog
            v-model:open="imapNameDialogOpen"
            :title="t('import.profile_name_title')"
            :description="t('import.profile_name_body')"
            :label="t('import.profile_name_label')"
            :initial-value="imapSuggestedName"
            :confirm-label="t('import.imap_profile_save')"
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
          />
          <Button class="ml-auto" :disabled="!imapValid" @click="reviewImap">{{ t('import.review') }}</Button>
        </div>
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
