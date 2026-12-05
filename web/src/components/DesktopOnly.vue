<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useSession } from '@/composables/useSession'
import DesktopOnlyNote from '@/components/DesktopOnlyNote.vue'

// In the browser versions (demo and web app) some features can't work: there
// is no network inside the browser's VM, and nothing outside can reach it.
// Rather than hide them, show them greyed out and say where they do work.
// Outside the browser this renders its content as is.

const { t } = useI18n()
const { isDemo } = useSession()
</script>

<template>
  <div v-if="isDemo" class="space-y-2" :title="t('app.desktop_only_hint')">
    <DesktopOnlyNote />
    <fieldset disabled inert class="opacity-50 select-none min-w-0" aria-disabled="true">
      <slot />
    </fieldset>
  </div>
  <slot v-else />
</template>
