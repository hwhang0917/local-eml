<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { CircleAlert, FolderCheck, History, LoaderCircle, Lock } from '@lucide/vue'
import { useImports } from '@/composables/useImports'
import { useSession } from '@/composables/useSession'
import DesktopOnlyNote from '@/components/DesktopOnlyNote.vue'
import FolderPickButton from '@/components/FolderPickButton.vue'
import { api, type BackupFolderKind, type RestoreSummary } from '@/lib/api'
import { desktopOnlyClass, fieldClass, segmentClass } from '@/lib/utils'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'

// One place to bring a backup back. A backup folder (what Automatic backup
// writes, encrypted or not) restores everything as an import job; an export
// .zip or .db restores only metadata. The folder is checked as it's typed, so
// the passphrase field shows up only for an encrypted one.

const props = defineProps<{ suggestedDir?: string }>()
const { t } = useI18n()
const { isDemo } = useSession()

type Mode = 'folder' | 'file'
const mode = ref<Mode>(isDemo.value ? 'file' : 'folder')

// --- Backup folder ---------------------------------------------------------
const router = useRouter()
const { startFolderRestore } = useImports()
const dir = ref('')
const kind = ref<BackupFolderKind | null>(null)
const messages = ref(0)
const checking = ref(false)
const useKey = ref(false)
const secret = ref('')
const folderBusy = ref(false)
let timer: number | undefined
let seq = 0

watch(dir, (v) => {
  window.clearTimeout(timer)
  kind.value = null
  const d = v.trim()
  if (!d) return
  checking.value = true
  timer = window.setTimeout(() => inspect(d), 350)
})
onUnmounted(() => window.clearTimeout(timer))

async function inspect(d: string) {
  const mine = ++seq
  try {
    const r = await api.inspectBackupFolder(d)
    if (mine !== seq) return
    kind.value = r.kind
    messages.value = r.messages
  } catch {
    // Not a full path yet, most likely; say nothing until it is one.
    if (mine === seq) kind.value = null
  } finally {
    if (mine === seq) checking.value = false
  }
}

const folderReady = computed(() =>
  !checking.value && (kind.value === 'plain' || (kind.value === 'encrypted' && secret.value.trim() !== '')))

async function runFolderRestore() {
  if (!folderReady.value || folderBusy.value) return
  folderBusy.value = true
  try {
    const encrypted = kind.value === 'encrypted'
    await startFolderRestore({
      dir: dir.value.trim(),
      ...(encrypted ? (useKey.value ? { recovery_key: secret.value.trim() } : { passphrase: secret.value }) : {}),
    })
    secret.value = ''
    toast.success(t('restore.folder_started'))
    router.push({ name: 'import' })
  } catch (e) {
    toast.error(t('restore.error'), { description: String(e) })
  } finally {
    folderBusy.value = false
  }
}

// --- Export file -----------------------------------------------------------
const file = ref<File | null>(null)
const fileBusy = ref(false)
const result = ref<RestoreSummary | null>(null)
const confirmOpen = ref(false)

function onFileChange(e: Event) {
  file.value = (e.target as HTMLInputElement).files?.[0] ?? null
  result.value = null
}

async function runFileRestore() {
  const f = file.value
  if (!f || fileBusy.value) return
  fileBusy.value = true
  try {
    result.value = await api.restoreBackup(f)
    toast.success(t('restore.done_title'))
  } catch (e) {
    toast.error(t('restore.error'), { description: String(e) })
  } finally {
    fileBusy.value = false
  }
}
</script>

<template>
  <Card class="p-4 sm:p-6 space-y-4" data-testid="restore-card">
    <div class="flex items-start gap-3">
      <History class="mt-1 h-5 w-5 shrink-0 text-muted-foreground" />
      <div>
        <h3 class="text-lg font-semibold mb-1">{{ t('restore.title') }}</h3>
        <p class="text-sm text-muted-foreground">{{ t('restore.intro') }}</p>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <div class="inline-flex max-w-full flex-wrap gap-1 p-1 rounded-lg bg-muted" role="radiogroup" :aria-label="t('restore.title')">
        <button
          type="button"
          role="radio"
          :aria-checked="mode === 'folder'"
          :aria-disabled="isDemo || undefined"
          :class="[segmentClass(mode === 'folder'), isDemo && desktopOnlyClass]"
          :title="isDemo ? t('app.desktop_only_hint') : undefined"
          data-testid="restore-mode-folder"
          @click="!isDemo && (mode = 'folder')"
        >
          {{ t('restore.mode_folder') }}
        </button>
        <button
          type="button"
          role="radio"
          :aria-checked="mode === 'file'"
          :class="segmentClass(mode === 'file')"
          data-testid="restore-mode-file"
          @click="mode = 'file'"
        >
          {{ t('restore.mode_file') }}
        </button>
      </div>
      <DesktopOnlyNote v-if="isDemo" />
    </div>

    <template v-if="mode === 'folder'">
      <p class="text-sm text-muted-foreground">{{ t('restore.folder_hint') }}</p>
      <div class="space-y-1">
        <label for="restore-dir" class="text-sm">{{ t('restore.folder') }}</label>
        <div class="flex flex-wrap gap-2">
          <input
            id="restore-dir"
            v-model="dir"
            class="min-w-[12rem] flex-1 basis-0"
            :class="fieldClass"
            :placeholder="props.suggestedDir"
            spellcheck="false"
            autocomplete="off"
            data-testid="restore-dir"
          />
          <FolderPickButton :title="t('restore.pick_title')" :start="dir.trim() || props.suggestedDir" @picked="dir = $event" />
        </div>
      </div>

      <p v-if="checking" class="flex items-center gap-2 text-sm text-muted-foreground" aria-live="polite">
        <LoaderCircle class="h-4 w-4 animate-spin" />{{ t('restore.checking') }}
      </p>
      <p v-else-if="kind === 'plain'" class="flex items-center gap-2 text-sm" aria-live="polite" data-testid="restore-kind">
        <FolderCheck class="h-4 w-4 shrink-0 text-green-600" />{{ t('restore.kind_plain', { n: messages }, messages) }}
      </p>
      <p v-else-if="kind === 'encrypted'" class="flex items-center gap-2 text-sm" aria-live="polite" data-testid="restore-kind">
        <Lock class="h-4 w-4 shrink-0 text-green-600" />{{ t('restore.kind_encrypted', { n: messages }, messages) }}
      </p>
      <p v-else-if="kind === 'none' || kind === 'missing'" class="flex items-center gap-2 text-sm text-destructive" aria-live="polite" data-testid="restore-kind">
        <CircleAlert class="h-4 w-4 shrink-0" />{{ t(`restore.kind_${kind}`) }}
      </p>

      <div v-if="kind === 'encrypted' && !checking" class="space-y-2 rounded-lg border border-hairline p-3">
        <div class="flex gap-4 text-sm" role="radiogroup">
          <label class="flex items-center gap-1.5"><input v-model="useKey" type="radio" :value="false" /> {{ t('restore.with_pass') }}</label>
          <label class="flex items-center gap-1.5"><input v-model="useKey" type="radio" :value="true" /> {{ t('restore.with_key') }}</label>
        </div>
        <input
          v-model="secret"
          :type="useKey ? 'text' : 'password'"
          :class="fieldClass"
          :placeholder="useKey ? 'AGE-SECRET-KEY-1…' : ''"
          :aria-label="useKey ? t('restore.with_key') : t('restore.with_pass')"
          autocomplete="off"
          spellcheck="false"
          data-testid="restore-secret"
          @keydown.enter.prevent="runFolderRestore"
        />
      </div>

      <div class="flex justify-end">
        <Button :disabled="!folderReady || folderBusy" data-testid="restore-folder-start" @click="runFolderRestore">
          {{ folderBusy ? t('restore.busy') : t('restore.start') }}
        </Button>
      </div>
    </template>

    <template v-else>
      <p class="text-sm text-muted-foreground">{{ t('restore.file_hint') }}</p>
      <input
        type="file"
        accept=".db,.zip"
        :class="fieldClass"
        class="cursor-pointer"
        data-testid="restore-file"
        @change="onFileChange"
      />
      <p class="text-xs text-muted-foreground">{{ t('restore.password_note') }}</p>

      <div v-if="result" class="text-sm rounded-md border border-border p-3 space-y-1">
        <p class="font-medium">{{ t('restore.done_title') }}</p>
        <p class="text-muted-foreground">
          {{ t('restore.summary', {
            emails: result.emails,
            categories: result.categories,
            settings: result.settings,
            profiles: result.imap_profiles + result.s3_profiles,
          }) }}
        </p>
      </div>

      <div class="flex justify-end">
        <Button :disabled="!file || fileBusy" @click="confirmOpen = true">
          {{ fileBusy ? t('restore.busy') : t('restore.start') }}
        </Button>
        <ConfirmDialog
          v-model:open="confirmOpen"
          :title="t('restore.title')"
          :description="t('restore.confirm')"
          :confirm-label="t('restore.start')"
          :cancel-label="t('import.cancel')"
          @confirm="runFileRestore"
        />
      </div>
    </template>
  </Card>
</template>
