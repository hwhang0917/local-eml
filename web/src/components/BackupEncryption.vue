<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { Lock, LockOpen } from '@lucide/vue'
import { api, type BackupState } from '@/lib/api'
import { dialogClass, fieldClass } from '@/lib/utils'
import Button from '@/components/ui/Button.vue'
import CopyBlock from '@/components/CopyBlock.vue'

// Encrypting the backup folder with age. The library keeps only the public
// key, so it can add to the backup but not read it; the private key lives in
// the folder's key.age under the passphrase, and is shown once as a
// recovery key. See internal/backupcrypt.

const props = defineProps<{ state: BackupState }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()

const MIN = 12
const setupDialog = ref<HTMLDialogElement | null>(null)
const keyDialog = ref<HTMLDialogElement | null>(null)
const offDialog = ref<HTMLDialogElement | null>(null)
const pass = ref('')
const pass2 = ref('')
const busy = ref(false)
const recoveryKey = ref('')
const saved = ref(false)

const passOK = computed(() => [...pass.value].length >= MIN && pass.value === pass2.value)

function openSetup() {
  pass.value = ''
  pass2.value = ''
  setupDialog.value?.showModal()
}

async function enable() {
  if (!passOK.value || busy.value) return
  busy.value = true
  try {
    const r = await api.enableBackupEncryption(pass.value)
    setupDialog.value?.close()
    pass.value = pass2.value = ''
    emit('changed')
    if (r.recovery_key) {
      recoveryKey.value = r.recovery_key
      saved.value = false
      keyDialog.value?.showModal()
    } else {
      toast.success(t('backup.enc.reused'))
    }
  } catch (e) {
    toast.error(t('backup.enc.error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}

function downloadKey() {
  const text = `${t('backup.enc.key_file_header')}\n${recoveryKey.value}\n`
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain' }))
  const a = document.createElement('a')
  a.href = url
  a.download = 'local-eml-backup-recovery-key.txt'
  a.click()
  URL.revokeObjectURL(url)
}

function closeKey() {
  recoveryKey.value = ''
  keyDialog.value?.close()
  toast.success(t('backup.enc.on'))
}

async function disable() {
  busy.value = true
  try {
    await api.disableBackupEncryption()
    offDialog.value?.close()
    emit('changed')
  } catch (e) {
    toast.error(t('backup.enc.error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="rounded-lg border border-hairline p-3 space-y-2" data-testid="backup-encryption">
    <div class="flex flex-wrap items-center gap-3">
      <component :is="props.state.encrypted ? Lock : LockOpen" class="h-4 w-4 shrink-0"
                 :class="props.state.encrypted ? 'text-green-600' : 'text-muted-foreground'" aria-hidden="true" />
      <div class="flex-1 min-w-[12rem]">
        <p class="text-xs font-medium uppercase tracking-wide text-muted-foreground">{{ t('backup.enc.label') }}</p>
        <p class="text-sm font-medium">
          {{ props.state.encrypted ? t('backup.enc.status_on') : t('backup.enc.status_off') }}
        </p>
        <p class="text-xs text-muted-foreground">
          {{ props.state.encrypted ? t('backup.enc.help_on') : t('backup.enc.help_off') }}
        </p>
      </div>
      <Button v-if="!props.state.encrypted" size="sm" variant="outline"
              :disabled="!props.state.dir || props.state.running" data-testid="backup-encrypt"
              @click="openSetup">
        {{ t('backup.enc.turn_on') }}
      </Button>
      <Button v-else size="sm" variant="ghost" :disabled="props.state.running" @click="offDialog?.showModal()">
        {{ t('backup.enc.turn_off') }}
      </Button>
    </div>
    <p v-if="!props.state.dir" class="text-xs text-muted-foreground">{{ t('backup.enc.need_folder') }}</p>

    <dialog ref="setupDialog" aria-labelledby="enc-setup-title" :class="dialogClass">
      <form class="space-y-3 p-5" @submit.prevent="enable">
        <h2 id="enc-setup-title" class="font-semibold">{{ t('backup.enc.setup_title') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('backup.enc.setup_body') }}</p>
        <label class="block space-y-1">
          <span class="text-sm">{{ t('backup.enc.passphrase') }}</span>
          <input v-model="pass" type="password" autocomplete="new-password" :class="fieldClass" data-testid="enc-pass" />
        </label>
        <label class="block space-y-1">
          <span class="text-sm">{{ t('backup.enc.passphrase_again') }}</span>
          <input v-model="pass2" type="password" autocomplete="new-password" :class="fieldClass" data-testid="enc-pass2" />
        </label>
        <p class="text-xs" :class="pass && !passOK ? 'text-destructive' : 'text-muted-foreground'">
          {{ pass2 && pass !== pass2 ? t('backup.enc.mismatch') : t('backup.enc.min', { n: MIN }) }}
        </p>
        <div class="flex justify-end gap-2">
          <Button type="button" variant="ghost" size="sm" :disabled="busy" @click="setupDialog?.close()">
            {{ t('backup.enc.cancel') }}
          </Button>
          <Button type="submit" size="sm" :disabled="busy || !passOK" data-testid="enc-submit">
            {{ busy ? t('backup.enc.working') : t('backup.enc.turn_on') }}
          </Button>
        </div>
      </form>
    </dialog>

    <dialog ref="keyDialog" aria-labelledby="enc-key-title" :class="dialogClass" @cancel.prevent>
      <div class="space-y-3 p-5">
        <h2 id="enc-key-title" class="font-semibold">{{ t('backup.enc.key_title') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('backup.enc.key_body') }}</p>
        <CopyBlock :text="recoveryKey" />
        <Button size="sm" variant="outline" @click="downloadKey">{{ t('backup.enc.key_download') }}</Button>
        <label class="flex items-start gap-2 text-sm">
          <input v-model="saved" type="checkbox" class="mt-1" data-testid="enc-saved" />
          <span>{{ t('backup.enc.key_saved') }}</span>
        </label>
        <div class="flex justify-end">
          <Button size="sm" :disabled="!saved" data-testid="enc-done" @click="closeKey">{{ t('backup.enc.done') }}</Button>
        </div>
      </div>
    </dialog>

    <dialog ref="offDialog" aria-labelledby="enc-off-title" :class="dialogClass">
      <div class="space-y-3 p-5">
        <h2 id="enc-off-title" class="font-semibold">{{ t('backup.enc.off_title') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('backup.enc.off_body') }}</p>
        <div class="flex justify-end gap-2">
          <Button variant="ghost" size="sm" :disabled="busy" @click="offDialog?.close()">{{ t('backup.enc.cancel') }}</Button>
          <Button variant="destructive" size="sm" :disabled="busy" @click="disable">{{ t('backup.enc.turn_off') }}</Button>
        </div>
      </div>
    </dialog>
  </div>
</template>
