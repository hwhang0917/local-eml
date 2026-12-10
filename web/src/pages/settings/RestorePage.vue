<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useImports } from '@/composables/useImports'
import DesktopOnly from '@/components/DesktopOnly.vue'
import { api } from '@/lib/api'
import type { RestoreSummary } from '@/lib/api'
import { fieldClass } from '@/lib/utils'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'

const { t } = useI18n()

const restoreFile = ref<File | null>(null)
const restoreBusy = ref(false)
const restoreResult = ref<RestoreSummary | null>(null)
const confirmOpen = ref(false)

function onRestoreFileChange(e: Event) {
  restoreFile.value = (e.target as HTMLInputElement).files?.[0] ?? null
  restoreResult.value = null
}

// An encrypted backup folder (see BackupEncryption.vue) is read in place:
// the server imports its messages as a job and then merges its database.
const router = useRouter()
const { startEncryptedRestore } = useImports()
const encDir = ref('')
const encSecret = ref('')
const encUseKey = ref(false)
const encBusy = ref(false)
const encReady = computed(() => encDir.value.trim() !== '' && encSecret.value.trim() !== '')

async function runEncryptedRestore() {
  if (!encReady.value || encBusy.value) return
  encBusy.value = true
  try {
    await startEncryptedRestore({
      dir: encDir.value.trim(),
      ...(encUseKey.value ? { recovery_key: encSecret.value.trim() } : { passphrase: encSecret.value }),
    })
    encSecret.value = ''
    toast.success(t('restore.enc_started'))
    router.push({ name: 'import' })
  } catch (e) {
    toast.error(t('restore.error'), { description: String(e) })
  } finally {
    encBusy.value = false
  }
}

async function runRestore() {
  const f = restoreFile.value
  if (!f || restoreBusy.value) return
  restoreBusy.value = true
  try {
    restoreResult.value = await api.restoreBackup(f)
    toast.success(t('restore.done_title'))
  } catch (e) {
    toast.error(t('restore.error'), { description: String(e) })
  } finally {
    restoreBusy.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
  <Card class="p-6 space-y-4">
    <div>
      <h3 class="text-lg font-semibold mb-1">{{ t('restore.title') }}</h3>
      <p class="text-sm text-muted-foreground">{{ t('restore.hint') }}</p>
    </div>

    <input
      type="file"
      accept=".db,.zip"
      :class="fieldClass"
      class="cursor-pointer"
      @change="onRestoreFileChange"
    />

    <p class="text-sm text-muted-foreground">{{ t('restore.password_note') }}</p>

    <div v-if="restoreResult" class="text-sm rounded-md border border-border p-3 space-y-1">
      <p class="font-medium">{{ t('restore.done_title') }}</p>
      <p class="text-muted-foreground">
        {{ t('restore.summary', {
          emails: restoreResult.emails,
          categories: restoreResult.categories,
          settings: restoreResult.settings,
          profiles: restoreResult.imap_profiles + restoreResult.s3_profiles,
        }) }}
      </p>
    </div>

    <div class="flex justify-end">
      <Button :disabled="!restoreFile || restoreBusy" @click="confirmOpen = true">
        {{ restoreBusy ? t('restore.busy') : t('restore.start') }}
      </Button>
      <ConfirmDialog
        v-model:open="confirmOpen"
        :title="t('restore.title')"
        :description="t('restore.confirm')"
        :confirm-label="t('restore.start')"
        :cancel-label="t('import.cancel')"
        @confirm="runRestore"
      />
    </div>
  </Card>

  <DesktopOnly>
  <Card class="p-6 space-y-4" data-testid="restore-encrypted">
    <div>
      <h3 class="text-lg font-semibold mb-1">{{ t('restore.enc_title') }}</h3>
      <p class="text-sm text-muted-foreground">{{ t('restore.enc_hint') }}</p>
    </div>
    <label class="block space-y-1">
      <span class="text-sm">{{ t('restore.enc_folder') }}</span>
      <input v-model="encDir" :class="fieldClass" spellcheck="false" autocomplete="off" data-testid="restore-enc-dir" />
    </label>
    <div class="flex gap-4 text-sm" role="radiogroup">
      <label class="flex items-center gap-1.5"><input v-model="encUseKey" type="radio" :value="false" /> {{ t('restore.enc_with_pass') }}</label>
      <label class="flex items-center gap-1.5"><input v-model="encUseKey" type="radio" :value="true" /> {{ t('restore.enc_with_key') }}</label>
    </div>
    <input
      v-model="encSecret"
      :type="encUseKey ? 'text' : 'password'"
      :class="fieldClass"
      :placeholder="encUseKey ? 'AGE-SECRET-KEY-1…' : ''"
      :aria-label="encUseKey ? t('restore.enc_with_key') : t('restore.enc_with_pass')"
      autocomplete="off"
      spellcheck="false"
      data-testid="restore-enc-secret"
    />
    <div class="flex justify-end">
      <Button :disabled="!encReady || encBusy" data-testid="restore-enc-start" @click="runEncryptedRestore">
        {{ encBusy ? t('restore.busy') : t('restore.enc_start') }}
      </Button>
    </div>
  </Card>
  </DesktopOnly>
  </div>
</template>
