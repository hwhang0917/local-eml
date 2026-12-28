<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { Undo2 } from '@lucide/vue'
import { api } from '@/lib/api'
import Button from '@/components/ui/Button.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'

const { t, locale } = useI18n()
const count = ref<number | null>(null)
const confirmOpen = ref(false)
const busy = ref(false)

onMounted(async () => {
  try {
    count.value = (await api.getBlockedEmails()).count
  } catch (e) {
    toast.error(t('blocked.load_error'), { description: String(e) })
  }
})

async function clear() {
  if (busy.value) return
  busy.value = true
  try {
    await api.clearBlockedEmails()
    count.value = 0
    toast.success(t('blocked.cleared'))
  } catch (e) {
    toast.error(t('blocked.clear_error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="space-y-2" data-testid="blocked-emails">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
      <h3 class="text-sm font-medium">{{ t('blocked.title') }}</h3>
      <Button size="sm" variant="outline" :disabled="!count || busy" data-testid="blocked-emails-clear" @click="confirmOpen = true">
        <Undo2 class="h-3.5 w-3.5" />
        <span class="ml-1.5">{{ t('blocked.clear') }}</span>
      </Button>
    </div>
    <p v-if="count !== null" class="text-sm" data-testid="blocked-emails-count">
      {{ t('blocked.count', { count: count.toLocaleString(locale) }, count) }}
    </p>
    <p class="text-xs text-muted-foreground">{{ t('blocked.help') }}</p>
    <ConfirmDialog
      v-model:open="confirmOpen"
      :title="t('blocked.clear_title')"
      :description="t('blocked.clear_body')"
      :confirm-label="t('blocked.clear')"
      :cancel-label="t('library.bulk_delete_cancel')"
      @confirm="clear"
    />
  </div>
</template>
