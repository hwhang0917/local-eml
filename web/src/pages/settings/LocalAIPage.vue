<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { toast } from 'vue-sonner'
import { Cpu, Gauge, RefreshCw, TriangleAlert } from '@lucide/vue'
import { api, type AIHardware, type AIInfo, type AILoaded, type AIModels } from '@/lib/api'
import { useSession } from '@/composables/useSession'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import Switch from '@/components/ui/Switch.vue'
import CopyBlock from '@/components/CopyBlock.vue'
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from '@/components/ui/select'

// Ask AI with a model the user runs in Ollama on this computer. The server
// refuses any address that isn't this computer, so the switch can say
// plainly that mail never leaves it.

const { t } = useI18n()
const { refresh: refreshSession } = useSession()
const info = ref<AIInfo | null>(null)
const models = ref<AIModels | null>(null)
const url = ref('')
const busy = ref(false)
const checking = ref(false)
const hw = ref<AIHardware | null>(null)
const loaded = ref<AILoaded | null>(null)

onMounted(async () => {
  try {
    info.value = await api.getAI()
    url.value = info.value.url
  } catch (e) {
    toast.error(t('ai.load_error'), { description: String(e) })
    return
  }
  void api.getAIHardware().then((h) => (hw.value = h)).catch(() => {})
  await check()
})

async function check() {
  checking.value = true
  try {
    models.value = await api.getAIModels()
    loaded.value = models.value.reachable ? await api.getAILoaded().catch(() => null) : null
  } catch (e) {
    models.value = { reachable: false, error: String(e), models: [] }
  } finally {
    checking.value = false
  }
}

async function save(change: Parameters<typeof api.setAI>[0], done?: string) {
  busy.value = true
  try {
    info.value = await api.setAI(change)
    url.value = info.value.url
    void refreshSession()
    if (done) toast.success(done)
    return true
  } catch (e) {
    toast.error(t('ai.error'), { description: String(e).replace(/^\d+ [^:]*: /, '') })
    return false
  } finally {
    busy.value = false
  }
}

const enabled = computed({
  get: () => info.value?.enabled ?? false,
  set: (on: boolean) => void save({ enabled: on }, t(on ? 'ai.on' : 'ai.off')),
})

const urlChanged = computed(() => info.value != null && url.value.trim() !== info.value.url)

async function saveURL() {
  if (await save({ url: url.value }, t('ai.url_saved'))) await check()
}

const model = computed({
  get: () => info.value?.model ?? '',
  set: (m: string) => void save({ model: m }),
})

// A saved model that Ollama no longer has still shows, so the choice isn't
// silently lost.
const modelNames = computed(() => {
  const names = (models.value?.models ?? []).map((m) => m.name)
  if (info.value?.model && !names.includes(info.value.model)) names.unshift(info.value.model)
  return names
})

function sizeLabel(name: string): string {
  const m = models.value?.models.find((x) => x.name === name)
  if (!m) return ''
  const gb = m.size / 1e9
  return [m.parameter_size, gb ? `${gb.toFixed(1)} GB` : ''].filter(Boolean).join(' · ')
}

// One download command on the page: the suggested model, or qwen3:8b until
// the hardware check answers.
const PULL = computed(() => `ollama pull ${hw.value?.model ?? 'qwen3:8b'}`)

const gib = (n: number) => `${Math.round(n / 2 ** 30)} GB`

// One sentence on what the model would run on.
const hwLine = computed(() => {
  const h = hw.value
  if (!h || h.unknown) return t('ai.hw_unknown')
  const gpus = h.hardware.gpus ?? []
  if (gpus.length) return t('ai.hw_gpu', { name: gpus.map((g) => g.name).join(', '), mem: gib(gpus.reduce((a, g) => a + g.vram, 0)) })
  if (h.accel === 'apple') return t('ai.hw_apple', { mem: gib(h.hardware.ram) })
  return t('ai.hw_cpu', { mem: gib(h.hardware.ram) })
})

const suggestedInstalled = computed(() => !!hw.value && modelNames.value.includes(hw.value.model))
const suggestedInUse = computed(() => !!hw.value && info.value?.model === hw.value.model)

// Share of the chosen model Ollama holds in GPU memory, once it is loaded.
const gpuShare = computed(() => {
  const l = loaded.value
  if (!l?.loaded || !l.size) return null
  return Math.min(100, Math.round(((l.size_vram ?? 0) / l.size) * 100))
})
</script>

<template>
  <div class="space-y-6">
    <Card class="p-6 space-y-4">
      <div class="flex items-start justify-between gap-4">
        <div class="space-y-1">
          <h2 class="text-lg font-semibold">{{ t('ai.title') }}</h2>
          <p class="text-sm text-muted-foreground break-keep">{{ t('ai.help') }}</p>
        </div>
        <Switch v-model="enabled" :disabled="!info || busy" :aria-label="t('ai.toggle')" class="mt-1" data-testid="ai-switch" />
      </div>
      <ul class="text-sm text-muted-foreground space-y-1 list-disc pl-5 break-keep">
        <li>{{ t('ai.point_local') }}</li>
        <li>{{ t('ai.point_readonly') }}</li>
        <li>{{ t('ai.point_offline') }}</li>
        <li>{{ t('ai.point_masked') }}</li>
      </ul>
    </Card>

    <Card class="p-6 space-y-4">
      <h2 class="text-lg font-semibold">{{ t('ai.server_title') }}</h2>
      <div class="space-y-2">
        <label class="text-sm font-medium" for="ai-url">{{ t('ai.url') }}</label>
        <div class="flex gap-2">
          <Input id="ai-url" v-model="url" placeholder="http://127.0.0.1:11434" class="max-w-md font-mono" data-testid="ai-url" />
          <Button v-if="urlChanged" :disabled="busy" @click="saveURL">{{ t('ai.save') }}</Button>
        </div>
        <p class="text-xs text-muted-foreground break-keep">{{ t('ai.url_help') }}</p>
      </div>

      <div class="flex items-center gap-2 text-sm" data-testid="ai-status">
        <span
          :class="['h-2 w-2 rounded-full', models?.reachable ? 'bg-emerald-500' : checking ? 'bg-muted-foreground' : 'bg-red-500']"
          aria-hidden="true"
        />
        <span v-if="checking">{{ t('ai.checking') }}</span>
        <span v-else-if="models?.reachable">{{ t('ai.reachable', { n: models.models.length }, models.models.length) }}</span>
        <span v-else class="break-keep">{{ t('ai.unreachable') }}</span>
        <Button variant="ghost" size="sm" :disabled="checking" :aria-label="t('ai.recheck')" @click="check">
          <RefreshCw class="h-3.5 w-3.5" />
        </Button>
      </div>
      <div v-if="models && !models.reachable && !checking" class="space-y-2 text-sm text-muted-foreground break-keep">
        <p>{{ hw ? t('ai.install_help_suggested') : t('ai.install_help') }}</p>
        <CopyBlock v-if="!hw" :text="PULL" />
      </div>

      <div v-if="hw" class="space-y-2 border-t border-hairline pt-4" data-testid="ai-suggest">
        <h3 class="flex items-center gap-1.5 text-sm font-medium"><Gauge class="h-4 w-4" aria-hidden="true" />{{ t('ai.suggest_title') }}</h3>
        <p class="text-sm text-muted-foreground break-keep">{{ hwLine }}</p>
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-sm break-keep">
            {{ t('ai.suggest_model', { model: hw.model, size: hw.size_gb }) }}
          </span>
          <span v-if="suggestedInUse" class="rounded-full bg-muted px-2 py-0.5 text-xs text-muted-foreground">{{ t('ai.suggest_in_use') }}</span>
          <Button v-else-if="suggestedInstalled" size="sm" variant="outline" :disabled="busy" @click="model = hw.model">
            {{ t('ai.suggest_use') }}
          </Button>
        </div>
        <CopyBlock v-if="!suggestedInstalled" :text="PULL" />
        <p v-if="hw.too_small" class="flex gap-1.5 text-sm text-amber-700 dark:text-amber-300 break-keep">
          <TriangleAlert class="h-4 w-4 mt-0.5 shrink-0" aria-hidden="true" />{{ t('ai.suggest_too_small') }}
        </p>
        <p v-else-if="hw.accel === 'cpu'" class="text-xs text-muted-foreground break-keep">{{ t('ai.suggest_cpu_slow') }}</p>
      </div>

      <div class="space-y-2 border-t border-hairline pt-4">
        <label class="block text-sm font-medium">{{ t('ai.model') }}</label>
        <Select v-model="model" :disabled="busy || modelNames.length === 0">
          <SelectTrigger class="w-80" data-testid="ai-model">
            <SelectValue>
              <span v-if="model" class="flex items-center gap-2"><Cpu class="h-3.5 w-3.5" />{{ model }}</span>
              <span v-else class="text-muted-foreground">{{ t('ai.model_pick') }}</span>
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-for="m in modelNames" :key="m" :value="m">
              {{ m }} <span class="ml-2 text-xs text-muted-foreground">{{ sizeLabel(m) }}</span>
            </SelectItem>
          </SelectContent>
        </Select>
        <p class="text-xs text-muted-foreground break-keep">{{ t('ai.model_help') }}</p>
        <p v-if="gpuShare !== null && hw && hw.accel !== 'cpu'" data-testid="ai-gpu-share"
          :class="['flex gap-1.5 text-sm break-keep', gpuShare < 95 ? 'text-amber-700 dark:text-amber-300' : 'text-muted-foreground']">
          <TriangleAlert v-if="gpuShare < 95" class="h-4 w-4 mt-0.5 shrink-0" aria-hidden="true" />
          {{ gpuShare < 95 ? t('ai.spill', { model: loaded?.model, pct: gpuShare }) : t('ai.on_gpu', { model: loaded?.model }) }}
        </p>
        <p v-if="models?.reachable && models.models.length === 0" class="text-sm break-keep">
          {{ hw ? t('ai.no_models_suggested') : t('ai.no_models') }}
        </p>
        <CopyBlock v-if="!hw && models?.reachable && models.models.length === 0" :text="PULL" />
      </div>

      <div v-if="info?.enabled && info.model" class="border-t border-hairline pt-4">
        <RouterLink :to="{ name: 'ask' }">
          <Button>{{ t('ai.open_ask') }}</Button>
        </RouterLink>
      </div>
    </Card>
  </div>
</template>
