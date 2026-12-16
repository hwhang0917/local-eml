<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
import { loadClassicLibrary, loadFolderLibrary, showFolders } from '@/pages/libraryLayouts'

const LibraryPage = defineAsyncComponent(loadClassicLibrary)
const FolderLibrary = defineAsyncComponent(loadFolderLibrary)
</script>

<template>
  <FolderLibrary v-if="showFolders" />
  <LibraryPage v-else />
</template>
