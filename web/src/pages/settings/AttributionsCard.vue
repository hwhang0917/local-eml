<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { attributions } from '@/lib/attributions'
import { API_ROOT, UNKERNEL } from '@/lib/base'
import { useSession } from '@/composables/useSession'
import Card from '@/components/ui/Card.vue'
import { FileText } from '@lucide/vue'

const { t } = useI18n()
const { isDemo } = useSession()
</script>

<template>
  <Card class="p-4 sm:p-6 space-y-4">
    <h2 class="text-lg font-semibold">{{ t('settings.section.attributions') }}</h2>
    <p class="text-sm text-muted-foreground">{{ t('settings.attributions_intro') }}</p>
    <div class="text-sm">
      <a
        :href="`${API_ROOT}/THIRD_PARTY_NOTICES.txt`"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-1.5 text-primary hover:underline"
      >
        <FileText class="h-4 w-4" aria-hidden="true" />
        {{ t('settings.attributions_full') }}
      </a>
      <p class="text-xs text-muted-foreground mt-1">{{ t('settings.attributions_full_hint') }}</p>
    </div>
    <div v-if="isDemo" class="rounded-md border border-border p-4 space-y-2 text-sm">
      <h3 class="text-base font-semibold">{{ t('settings.attributions_web_title') }}</h3>
      <p class="text-muted-foreground">{{ t('settings.attributions_web_intro') }}</p>
      <div class="flex items-center justify-between gap-3">
        <a :href="UNKERNEL.url" target="_blank" rel="noopener noreferrer" class="text-primary hover:underline">{{ UNKERNEL.name }}</a>
        <span class="text-xs text-muted-foreground">{{ UNKERNEL.license }}</span>
      </div>
      <a :href="UNKERNEL.notices" target="_blank" rel="noopener noreferrer"
         class="inline-flex items-center gap-1.5 text-primary hover:underline">
        <FileText class="h-4 w-4" aria-hidden="true" />
        {{ t('settings.attributions_web_notices') }}
      </a>
    </div>
    <ul class="text-sm divide-y">
      <li
        v-for="a in attributions"
        :key="a.name"
        class="py-2 flex items-center justify-between gap-3"
      >
        <a
          :href="a.url"
          target="_blank"
          rel="noopener noreferrer"
          class="text-primary hover:underline"
        >{{ a.name }}</a>
        <span class="text-xs text-muted-foreground">{{ a.license }}</span>
      </li>
    </ul>
  </Card>
</template>
