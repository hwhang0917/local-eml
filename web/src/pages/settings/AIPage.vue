<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, RouterView } from 'vue-router'
import { toast } from 'vue-sonner'
import { api } from '@/lib/api'
import Card from '@/components/ui/Card.vue'
import Switch from '@/components/ui/Switch.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import DesktopOnly from '@/components/DesktopOnly.vue'

// Settings → AI: both ways an AI can read the archive, Ask with a model on
// this computer and outside agents over MCP, under one entry. Secret masking
// covers both, so it sits above the two tabs.

const { t } = useI18n()
const masked = ref<boolean | null>(null)
const busy = ref(false)
const confirmUnmask = ref(false)

onMounted(async () => {
  try {
    masked.value = (await api.getMCP()).mask_secrets
  } catch (e) {
    toast.error(t('agents.load_error'), { description: String(e) })
  }
})

// Turning masking off asks first: every AI then reads passwords and keys like
// any other text.
const maskSecrets = computed({
  get: () => masked.value ?? true,
  set: (on: boolean) => {
    if (on) void applyMask(true)
    else confirmUnmask.value = true
  },
})

async function applyMask(on: boolean) {
  busy.value = true
  try {
    masked.value = (await api.setMCPMaskSecrets(on)).mask_secrets
    toast.success(t(on ? 'agents.mask_on' : 'agents.mask_off'))
  } catch (e) {
    toast.error(t('agents.error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}

const tabs = computed(() => [
  { name: 'settings-ai-ask', label: t('ai.tab_ask') },
  { name: 'settings-agents', label: t('ai.tab_agents') },
])
</script>

<template>
  <DesktopOnly>
  <div class="space-y-6">
    <Card class="p-6">
      <div class="flex items-start justify-between gap-4">
        <div class="space-y-1">
          <h2 class="text-lg font-semibold">{{ t('agents.mask_title') }}</h2>
          <p class="text-sm text-muted-foreground break-keep">{{ t('agents.mask_help') }}</p>
          <p class="text-xs text-muted-foreground break-keep">{{ t('agents.mask_limits') }}</p>
        </div>
        <Switch
          v-model="maskSecrets"
          :disabled="masked === null || busy"
          :aria-label="t('agents.mask_title')"
          class="mt-1"
          data-testid="mcp-mask-secrets"
        />
      </div>
    </Card>

    <nav class="flex gap-1 border-b border-hairline" :aria-label="t('settings.section.ai')">
      <RouterLink
        v-for="tab in tabs"
        :key="tab.name"
        v-slot="{ isActive, navigate, href }"
        :to="{ name: tab.name }"
        custom
      >
        <a
          :href="href"
          :aria-current="isActive ? 'page' : undefined"
          :class="[
            '-mb-px border-b-2 px-3 py-2 text-sm transition-colors',
            isActive ? 'border-primary font-medium text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground',
          ]"
          :data-testid="`ai-tab-${tab.name}`"
          @click="navigate"
        >
          {{ tab.label }}
        </a>
      </RouterLink>
    </nav>

    <RouterView />

    <ConfirmDialog
      v-model:open="confirmUnmask"
      :title="t('agents.unmask_title')"
      :description="t('agents.unmask_body')"
      :confirm-label="t('agents.unmask_confirm')"
      :cancel-label="t('agents.cancel')"
      destructive
      @confirm="applyMask(false)"
    />
  </div>
  </DesktopOnly>
</template>
