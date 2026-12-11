<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { api, type JapanesePack } from '@/lib/api'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import Switch from '@/components/ui/Switch.vue'
import NeedsNetwork from '@/components/NeedsNetwork.vue'

const { t, locale } = useI18n()
// null until loaded, so the switch doesn't flash the wrong way.
const sound = ref<boolean | null>(null)
const busy = ref(false)
const pack = ref<JapanesePack | null>(null)
const packBusy = ref(false)

let timer: ReturnType<typeof setTimeout> | undefined

// While the pack downloads or readings are added, ask again twice a second.
function follow(p: JapanesePack | undefined) {
  if (p) pack.value = p
  clearTimeout(timer)
  if (pack.value && (pack.value.downloading || pack.value.indexing)) {
    timer = setTimeout(refresh, 500)
  }
}

async function refresh() {
  try {
    follow((await api.getSearchSettings()).japanese)
  } catch {
    timer = setTimeout(refresh, 2000)
  }
}

onMounted(async () => {
  try {
    const s = await api.getSearchSettings()
    sound.value = s.sound
    follow(s.japanese)
  } catch (e) {
    toast.error(t('search_settings.error'), { description: String(e) })
  }
})
onBeforeUnmount(() => clearTimeout(timer))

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

async function packAction(fn: () => Promise<JapanesePack>, failKey: string) {
  packBusy.value = true
  try {
    follow(await fn())
  } catch (e) {
    toast.error(t(failKey), { description: String(e) })
  } finally {
    packBusy.value = false
  }
}
const download = () => packAction(api.installJapanesePack, 'search_settings.ja.download_failed')
const cancel = () => packAction(api.cancelJapanesePack, 'search_settings.ja.download_failed')
const remove = () => packAction(api.removeJapanesePack, 'search_settings.ja.remove_failed')

function mb(bytes: number) {
  return (bytes / 1e6).toLocaleString(locale.value, { minimumFractionDigits: 1, maximumFractionDigits: 1 })
}
const num = (n: number) => n.toLocaleString(locale.value)
function pct(a: number, b: number) {
  return b > 0 ? `${Math.min(100, Math.round((a / b) * 100))}%` : '0%'
}

const state = computed(() => {
  const p = pack.value
  if (!p) return 'loading'
  if (p.downloading) return 'downloading'
  if (p.installed) return p.indexing ? 'indexing' : 'installed'
  return 'none'
})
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

      <div class="border-t pt-4 space-y-3" data-testid="japanese-pack" :data-state="state">
        <div>
          <div class="flex items-center gap-2 text-sm font-medium">
            {{ t('search_settings.ja.title') }}
            <span class="rounded-full bg-muted px-2 py-0.5 text-[11px] font-normal text-muted-foreground">
              {{ t('search_settings.ja.badge') }}
            </span>
          </div>
          <p class="text-xs text-muted-foreground">{{ t('search_settings.ja.help') }}</p>
        </div>

        <template v-if="pack && !pack.available">
          <p class="text-xs text-muted-foreground">{{ t('search_settings.ja.unavailable') }}</p>
        </template>

        <template v-else-if="state === 'none'">
          <NeedsNetwork>
            <div class="flex flex-wrap items-center gap-3">
              <Button size="sm" :disabled="packBusy" data-testid="japanese-download" @click="download">
                {{ t('search_settings.ja.download') }}
              </Button>
              <span class="text-xs text-muted-foreground">
                {{ t('search_settings.ja.size', { mb: mb(pack!.size) }) }}
              </span>
            </div>
          </NeedsNetwork>
          <p class="text-xs text-muted-foreground">{{ t('search_settings.ja.where') }}</p>
        </template>

        <template v-else-if="state === 'downloading'">
          <div
            class="h-2 w-full max-w-md overflow-hidden rounded-full bg-muted"
            role="progressbar"
            :aria-valuenow="pack!.received"
            :aria-valuemax="pack!.size"
          >
            <div class="h-full bg-primary transition-[width]" :style="{ width: pct(pack!.received, pack!.size) }" />
          </div>
          <div class="flex items-center gap-3">
            <span class="text-xs text-muted-foreground" aria-live="polite">
              {{ t('search_settings.ja.downloading', { got: mb(pack!.received), size: mb(pack!.size) }) }}
            </span>
            <Button variant="ghost" size="sm" :disabled="packBusy" @click="cancel">
              {{ t('search_settings.ja.cancel') }}
            </Button>
          </div>
        </template>

        <template v-else-if="state === 'indexing'">
          <div class="text-xs">{{ t('search_settings.ja.installed', { mb: mb(pack!.size) }) }}</div>
          <div
            class="h-2 w-full max-w-md overflow-hidden rounded-full bg-muted"
            role="progressbar"
            :aria-valuenow="pack!.done"
            :aria-valuemax="pack!.total"
          >
            <div class="h-full bg-primary transition-[width]" :style="{ width: pct(pack!.done, pack!.total) }" />
          </div>
          <div class="text-xs text-muted-foreground" aria-live="polite">
            {{ t('search_settings.ja.indexing', { done: num(pack!.done), total: num(pack!.total) }) }}
          </div>
          <p class="text-xs text-muted-foreground">{{ t('search_settings.ja.indexing_help') }}</p>
        </template>

        <template v-else-if="state === 'installed'">
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span class="inline-flex items-center gap-1.5 text-xs">
              <span class="h-2 w-2 rounded-full bg-green-600" aria-hidden="true" />
              {{ t('search_settings.ja.installed', { mb: mb(pack!.size) }) }}
            </span>
            <span class="text-xs text-muted-foreground">
              {{ t('search_settings.ja.read', { n: num(pack!.read) }, pack!.read) }}
            </span>
          </div>
          <div class="flex flex-wrap items-center gap-3">
            <Button variant="outline" size="sm" :disabled="packBusy" data-testid="japanese-remove" @click="remove">
              {{ t('search_settings.ja.remove') }}
            </Button>
            <span class="text-xs text-muted-foreground">{{ t('search_settings.ja.remove_help') }}</span>
          </div>
        </template>

        <p v-if="pack?.error" class="text-xs text-destructive" data-testid="japanese-error">
          {{ t('search_settings.ja.error', { error: pack.error }) }}
        </p>
        <p class="text-xs text-muted-foreground">{{ t('search_settings.ja.names') }}</p>
      </div>
    </Card>
  </div>
</template>
