<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { api } from '@/lib/api'
import Card from '@/components/ui/Card.vue'
import Switch from '@/components/ui/Switch.vue'

const { t } = useI18n()
// null until loaded, so the switch doesn't flash the wrong way.
const sound = ref<boolean | null>(null)
const busy = ref(false)

onMounted(async () => {
  try {
    sound.value = (await api.getSearchSettings()).sound
  } catch (e) {
    toast.error(t('search_settings.error'), { description: String(e) })
  }
})

async function setSound(on: boolean) {
  const before = sound.value
  sound.value = on
  busy.value = true
  try {
    await api.setSearchSettings({ sound: on })
    toast.success(t('search_settings.saved'))
  } catch (e) {
    sound.value = before
    toast.error(t('search_settings.error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <Card class="p-4 sm:p-6 space-y-5">
      <h2 class="text-lg font-semibold">{{ t('search_settings.title') }}</h2>

      <div class="flex items-start justify-between gap-4">
        <div>
          <div id="sound-label" class="text-sm font-medium">{{ t('search_settings.sound') }}</div>
          <p class="text-xs text-muted-foreground">{{ t('search_settings.sound_help') }}</p>
        </div>
        <Switch
          :model-value="sound ?? false"
          :disabled="sound === null || busy"
          aria-labelledby="sound-label"
          data-testid="search-sound"
          @update:model-value="setSound"
        />
      </div>

      <div class="border-t pt-4">
        <div class="flex items-center gap-2 text-sm font-medium">
          {{ t('search_settings.pinyin') }}
          <span class="rounded-full bg-muted px-2 py-0.5 text-[11px] font-normal text-muted-foreground">
            {{ t('search_settings.pinyin_badge') }}
          </span>
        </div>
        <p class="text-xs text-muted-foreground">{{ t('search_settings.pinyin_help') }}</p>
      </div>
    </Card>
  </div>
</template>
