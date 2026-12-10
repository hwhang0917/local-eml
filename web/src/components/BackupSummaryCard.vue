<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { ChevronRight, HardDrive, Lock } from '@lucide/vue'
import { api, type BackupState } from '@/lib/api'
import { formatDate } from '@/lib/format'
import Card from '@/components/ui/Card.vue'

// The Export page's pointer to Settings → Backup & restore, where automatic
// backups, their encryption and restoring are set up. It only shows the
// state, so there is one place to change it.

const { t } = useI18n()
const state = ref<BackupState | null>(null)
onMounted(async () => {
  try {
    state.value = await api.getBackup()
  } catch {
    // The link still works without a status line.
  }
})
const on = () => !!state.value && state.value.every !== 'off' && !!state.value.dir
const epochISO = (s?: number) => (s ? new Date(s * 1000).toISOString() : '')
</script>

<template>
  <Card class="p-4" data-testid="backup-summary">
    <RouterLink
      :to="{ name: 'settings-backup' }"
      class="flex items-center gap-3 rounded-md -m-1 p-1 hover:bg-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <HardDrive class="h-5 w-5 shrink-0 text-muted-foreground" />
      <div class="min-w-0 flex-1">
        <p class="font-medium">{{ t('backup.title') }}</p>
        <p v-if="state && on()" class="flex flex-wrap items-center gap-x-2 text-sm text-muted-foreground">
          <span class="truncate">{{ t('backup.link_on', { every: t(`backup.every_${state.every}`), dir: state.dir }) }}</span>
          <span v-if="state.encrypted" class="inline-flex items-center gap-1 text-green-700 dark:text-green-500">
            <Lock class="h-3.5 w-3.5" />{{ t('backup.enc.status_on') }}
          </span>
          <span v-if="state.last.at && state.last.ok">· {{ t('backup.link_last', { when: formatDate(epochISO(state.last.at)) }) }}</span>
          <span v-else-if="state.last.at" class="text-destructive">· {{ t('backup.link_failed') }}</span>
        </p>
        <p v-else class="text-sm text-muted-foreground">{{ t('backup.link_off') }}</p>
      </div>
      <span class="hidden sm:inline text-sm font-medium text-primary">
        {{ state && on() ? t('backup.link_manage') : t('backup.link_setup') }}
      </span>
      <ChevronRight class="h-4 w-4 shrink-0 text-muted-foreground" />
    </RouterLink>
  </Card>
</template>
