<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { api } from '@/lib/api'
import { useSession } from '@/composables/useSession'
import { useResync } from '@/composables/useResync'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import BlockedEmails from '@/components/BlockedEmails.vue'
import VerifyLibrary from '@/components/VerifyLibrary.vue'
import { FolderSync } from '@lucide/vue'

// Maintenance = the library checks that used to sit on About (Rescan, Verify)
// plus the single switch that was the whole Advanced page.
const { t } = useI18n()
const { session, isDemo, refresh } = useSession()
const busy = ref(false)

// Shared state: the rescan keeps running (and the button stays disabled) when
// the user leaves this page and comes back mid-job.
const { running: resyncing, start: startResync } = useResync()

async function resyncLibrary() {
  try {
    const st = await startResync()
    if (!st) return // already running elsewhere
    const summary = t('import.toast_summary', {
      processed: st.processed, dup: st.duplicates, err: st.errors,
    })
    if (st.status === 'done' && st.errors === 0) {
      toast.success(t('settings.resync_done'), { description: summary })
    } else {
      toast.error(t('settings.resync_error'), { description: summary })
    }
  } catch (e) {
    toast.error(t('settings.resync_error'), { description: String(e) })
  }
}

const mmap = computed(() => session.value?.database_mmap)
// The switch is read when the database opens, so a change waits for the next
// start; say so for as long as the saved choice and the running one differ.
const needsRestart = computed(() => !!mmap.value && mmap.value.saved !== mmap.value.active && !mmap.value.from_env)

// The checkbox only reflects the saved state; it changes after the server
// agrees, so a refused change never shows as applied.
async function onToggle() {
  if (!mmap.value || mmap.value.from_env || busy.value) return
  busy.value = true
  try {
    await api.setDatabaseMmap(!mmap.value.saved)
    await refresh()
  } catch (e) {
    toast.error(t('advanced.mmap_error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <Card class="p-4 sm:p-6 space-y-4" data-testid="settings-library-checks">
      <h2 class="text-lg font-semibold">{{ t('settings.section.maintenance') }}</h2>
      <div class="space-y-2">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
          <h3 class="text-sm font-medium">{{ t('settings.resync_section') }}</h3>
          <Button size="sm" variant="outline" :disabled="resyncing" @click="resyncLibrary">
            <FolderSync class="h-3.5 w-3.5" :class="resyncing ? 'animate-spin' : ''" />
            <span class="ml-1.5">{{ resyncing ? t('settings.resync_running') : t('settings.resync') }}</span>
          </Button>
        </div>
        <p class="text-xs text-muted-foreground">{{ t('settings.resync_help') }}</p>
      </div>

      <hr class="border-border" />

      <VerifyLibrary />

      <hr class="border-border" />

      <BlockedEmails />
    </Card>

    <Card class="p-4 sm:p-6 space-y-4">
      <h2 class="text-lg font-semibold">{{ t('advanced.mmap_title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('advanced.mmap_help') }}</p>

      <p v-if="isDemo" class="text-sm text-muted-foreground">{{ t('advanced.mmap_web') }}</p>
      <template v-else>
        <label class="flex items-start gap-2 text-sm">
          <input
            type="checkbox"
            class="mt-1"
            data-testid="mmap-toggle"
            :checked="mmap?.from_env ? mmap.active : (mmap?.saved ?? true)"
            :disabled="!mmap || mmap.from_env || busy"
            @click.prevent="onToggle"
          />
          <span>
            {{ t('advanced.mmap_toggle') }}
            <span class="block text-xs text-muted-foreground [overflow-wrap:anywhere]">{{ t('advanced.mmap_toggle_help') }}</span>
          </span>
        </label>

        <p v-if="mmap?.from_env" class="text-xs text-muted-foreground">
          {{ t('advanced.mmap_from_env', { name: 'LOCAL_EML_MMAP' }) }}
        </p>
        <div
          v-else-if="needsRestart"
          role="status"
          data-testid="mmap-restart"
          class="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-900 dark:border-amber-700 dark:bg-amber-950 dark:text-amber-100"
        >
          {{ t(mmap?.saved ? 'advanced.mmap_restart_on' : 'advanced.mmap_restart_off') }}
        </div>
      </template>
    </Card>
  </div>
</template>
