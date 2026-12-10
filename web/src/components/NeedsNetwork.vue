<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { WifiOff } from '@lucide/vue'
import { useSession } from '@/composables/useSession'

// Wraps a feature that connects to the internet (IMAP, S3, updates). While
// Offline mode is on it is shown greyed out with a note pointing at the
// switch; the server refuses it as well. Otherwise the content renders as is.

const { t } = useI18n()
const { isOffline } = useSession()
</script>

<template>
  <div v-if="isOffline" class="space-y-2" data-testid="needs-network">
    <p class="flex items-center gap-1.5 rounded-sm bg-accent p-3 text-sm">
      <WifiOff class="h-4 w-4 shrink-0" aria-hidden="true" />
      <span>
        {{ t('offline.needs_network') }}
        <RouterLink :to="{ name: 'settings-privacy' }" class="underline hover:text-foreground">
          {{ t('offline.settings_link') }}
        </RouterLink>
      </span>
    </p>
    <fieldset disabled inert class="opacity-50 select-none min-w-0 space-y-4" aria-disabled="true">
      <slot />
    </fieldset>
  </div>
  <slot v-else />
</template>
