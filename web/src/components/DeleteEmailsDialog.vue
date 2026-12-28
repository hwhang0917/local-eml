<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'

defineProps<{
  title: string
  description: string
  confirmLabel: string
  cancelLabel: string
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{
  /** block: imports and syncs should skip these emails from now on. */
  confirm: [block: boolean]
}>()

const { t } = useI18n()

// Unticked each time: blocking is a choice about these emails, not a setting.
const block = ref(false)
watch(open, (isOpen) => {
  if (isOpen) block.value = false
})
</script>

<!-- The confirm prompt for deleting emails, with the option to keep them out for good. -->
<template>
  <ConfirmDialog
    v-model:open="open"
    :title="title"
    :description="description"
    :confirm-label="confirmLabel"
    :cancel-label="cancelLabel"
    destructive
    @confirm="emit('confirm', block)"
  >
    <label class="mt-4 flex items-start gap-2 cursor-pointer" data-testid="delete-block">
      <input v-model="block" type="checkbox" class="mt-0.5" />
      <span class="text-sm">
        {{ t('blocked.option') }}
        <span class="block text-xs text-muted-foreground mt-0.5">{{ t('blocked.option_help') }}</span>
      </span>
    </label>
  </ConfirmDialog>
</template>
