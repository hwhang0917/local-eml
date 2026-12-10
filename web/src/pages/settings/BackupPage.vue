<script setup lang="ts">
import { onMounted, ref } from 'vue'
import DesktopOnly from '@/components/DesktopOnly.vue'
import BackupCard from '@/components/BackupCard.vue'
import RestoreCard from '@/components/RestoreCard.vue'
import { api } from '@/lib/api'

// Everything about backups lives here: where they go and how often, whether
// they're encrypted, and getting them back. The Export page only links here.

const suggestedDir = ref('')
onMounted(async () => {
  try {
    const s = await api.getBackup()
    suggestedDir.value = s.dir || s.default_dir
  } catch {
    // The restore form works without a suggestion.
  }
})
</script>

<template>
  <div class="space-y-6">
    <DesktopOnly><BackupCard /></DesktopOnly>
    <RestoreCard id="restore" class="scroll-mt-20" :suggested-dir="suggestedDir" />
  </div>
</template>
