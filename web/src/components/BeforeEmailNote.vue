<script setup lang="ts">
// Shown instead of "no matches" when a search only covers dates before
// email existed (searchesBeforeEmail). A small easter egg with a link to the
// docs section that explains the 1971 floor.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { docsUrl } from '@/lib/app'

const { t, locale } = useI18n()
const href = computed(() => docsUrl(locale.value) + 'search#before-1971')
</script>

<template>
  <span data-testid="before-email" class="block">{{ t('library.before_email') }}</span>
  <a :href="href" target="_blank" rel="noopener noreferrer" class="mx-auto mt-1 block w-fit text-xs underline underline-offset-2 hover:text-foreground">
    {{ t('library.before_email_link') }}
  </a>
</template>
