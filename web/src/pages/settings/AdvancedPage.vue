<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { api } from '@/lib/api'
import { useSession } from '@/composables/useSession'
import Card from '@/components/ui/Card.vue'

const { t } = useI18n()
const { session, isDemo, refresh } = useSession()
const busy = ref(false)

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
    <Card class="p-6 space-y-4">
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
            <span class="block text-xs text-muted-foreground">{{ t('advanced.mmap_toggle_help') }}</span>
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
