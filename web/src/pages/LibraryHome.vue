<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { mailLayout } from '@/lib/mailLayout'
import { atLeastLg } from '@/composables/useWidth'

// The Library route shows the layout chosen in Settings > Appearance. Three
// columns need room, so a narrow window keeps the classic list (and its
// separate email page) until it is wide again.
const LibraryPage = defineAsyncComponent(() => import('@/pages/LibraryPage.vue'))
const FolderLibrary = defineAsyncComponent(() => import('@/components/FolderLibrary.vue'))

const folders = computed(() => mailLayout.value === 'folders' && atLeastLg.value)
</script>

<template>
  <FolderLibrary v-if="folders" />
  <LibraryPage v-else />
</template>
