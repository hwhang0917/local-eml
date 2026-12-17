<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowLeft, ArrowRight } from '@lucide/vue'
import Button from '@/components/ui/Button.vue'

// bottom: the second copy under a list. Landmarks need distinct names, or a
// screen reader's landmark list shows two identical "Pagination" entries.
defineProps<{ info: string; canPrev: boolean; canNext: boolean; bottom?: boolean }>()
const emit = defineEmits<{ prev: []; next: [] }>()
const { t } = useI18n()
</script>

<template>
  <nav :aria-label="t(bottom ? 'library.pagination_bottom' : 'library.pagination')" class="flex items-center gap-3">
    <span class="text-sm text-muted-foreground whitespace-nowrap">{{ info }}</span>
    <div class="flex items-center gap-1">
      <!-- In the Library's toolbar (a size container named "bar") the words
           give way to arrows when space is short; elsewhere they always show. -->
      <Button variant="outline" size="sm" :disabled="!canPrev" :title="t('library.prev')" @click="emit('prev')">
        <ArrowLeft class="hidden h-4 w-4 @max-[84rem]/bar:inline" aria-hidden="true" />
        <span class="@max-[84rem]/bar:sr-only">{{ t('library.prev') }}</span>
      </Button>
      <Button variant="outline" size="sm" :disabled="!canNext" :title="t('library.next')" @click="emit('next')">
        <span class="@max-[84rem]/bar:sr-only">{{ t('library.next') }}</span>
        <ArrowRight class="hidden h-4 w-4 @max-[84rem]/bar:inline" aria-hidden="true" />
      </Button>
    </div>
  </nav>
</template>
