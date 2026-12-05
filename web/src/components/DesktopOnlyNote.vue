<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Monitor } from 'lucide-vue-next'
import { DESKTOP_APP_URL } from '@/lib/base'

// "Only in the downloaded app", with a link to get it. Shown next to
// features the browser versions keep greyed out.
const { t } = useI18n()
</script>

<template>
  <p class="flex items-center gap-1.5 text-xs text-muted-foreground">
    <Monitor class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
    <span>{{ t('app.desktop_only_hint') }}</span>
    <a :href="DESKTOP_APP_URL" target="_blank" rel="noopener noreferrer" class="underline hover:text-foreground">
      {{ t('app.demo_download') }}
    </a>
  </p>
</template>
