<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { FolderOpen, LoaderCircle } from '@lucide/vue'
import { api } from '@/lib/api'
import Button from '@/components/ui/Button.vue'

// "Browse…" next to a folder path field. A browser's own folder picker never
// tells the page the full path, so the server opens the operating system's
// folder window instead (see internal/folderpick). The button only shows on
// a computer where that works.

const props = defineProps<{ title: string; start?: string }>()
const emit = defineEmits<{ picked: [path: string] }>()
const { t } = useI18n()

let availability: Promise<boolean> | undefined
const available = ref(false)
const waiting = ref(false)

onMounted(async () => {
  availability ??= api.folderPickerState().then((s) => s.available).catch(() => false)
  available.value = await availability
})

async function pick() {
  if (waiting.value) return
  waiting.value = true
  try {
    const path = await api.pickFolder(props.title, props.start ?? '')
    if (path) emit('picked', path)
  } catch (e) {
    toast.error(t('folder_picker.error'), { description: String(e) })
  } finally {
    waiting.value = false
  }
}
</script>

<template>
  <Button
    v-if="available"
    type="button"
    variant="outline"
    class="shrink-0"
    :disabled="waiting"
    :title="waiting ? t('folder_picker.waiting') : undefined"
    data-testid="folder-pick"
    @click="pick"
  >
    <LoaderCircle v-if="waiting" class="h-4 w-4 animate-spin" />
    <FolderOpen v-else class="h-4 w-4" />
    {{ t('folder_picker.browse') }}
  </Button>
  <p v-if="waiting" class="basis-full text-xs text-muted-foreground" aria-live="polite">{{ t('folder_picker.waiting') }}</p>
</template>
