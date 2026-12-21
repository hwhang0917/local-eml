<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { useClipboard } from '@vueuse/core'
import { Check, Copy, Eye, EyeOff, ShieldAlert } from '@lucide/vue'
import { api, type MCPInfo } from '@/lib/api'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import Switch from '@/components/ui/Switch.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import CopyBlock from '@/components/CopyBlock.vue'
import DesktopOnly from '@/components/DesktopOnly.vue'

// Lets an AI agent (Claude Desktop, Claude Code, any MCP client) search and
// read the archive. Off by default; turning it on says plainly that what an
// agent reads goes to that agent's AI provider.

const { t } = useI18n()
const info = ref<MCPInfo | null>(null)
const busy = ref(false)
const confirmOn = ref(false)
const confirmRotate = ref(false)
const confirmUnmask = ref(false)
const reveal = ref(false)

type Client = 'claude-desktop' | 'claude-code' | 'codex' | 'grok' | 'pi' | 'other'
const client = ref<Client>('claude-desktop')
const clients: Client[] = ['claude-desktop', 'claude-code', 'codex', 'grok', 'pi', 'other']

onMounted(load)

async function load() {
  try {
    info.value = await api.getMCP()
  } catch (e) {
    toast.error(t('agents.load_error'), { description: String(e) })
  }
}

// The switch only reflects the saved state; it moves after the server agrees.
const enabled = computed({
  get: () => info.value?.enabled ?? false,
  set: (on: boolean) => {
    if (on) confirmOn.value = true
    else void apply(false)
  },
})

async function apply(on: boolean) {
  busy.value = true
  try {
    info.value = await api.setMCP(on)
    toast.success(t(on ? 'agents.on' : 'agents.off'))
  } catch (e) {
    toast.error(t('agents.error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}

// Secret masking: on unless the user turns it off. Turning it off asks
// first, since agents then read passwords and keys like any other text.
const maskSecrets = computed({
  get: () => info.value?.mask_secrets ?? true,
  set: (on: boolean) => {
    if (on) void applyMask(true)
    else confirmUnmask.value = true
  },
})

async function applyMask(on: boolean) {
  busy.value = true
  try {
    info.value = await api.setMCPMaskSecrets(on)
    toast.success(t(on ? 'agents.mask_on' : 'agents.mask_off'))
  } catch (e) {
    toast.error(t('agents.error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}

async function rotate() {
  busy.value = true
  try {
    info.value = await api.rotateMCPToken()
    toast.success(t('agents.rotated'))
  } catch (e) {
    toast.error(t('agents.error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}

const token = computed(() => info.value?.token ?? '')
// Enough of the token to tell two apart, never enough to use.
const masked = computed(() => (token.value ? token.value.slice(0, 13) + '•'.repeat(12) : ''))
const shownToken = computed(() => (reveal.value ? token.value : masked.value))

const desktopConfig = computed(() => {
  const i = info.value
  if (!i) return ''
  // Desktop agents start the bridge themselves; it reads the token from the
  // data folder, so this config holds no secret. Under WSL, a Windows app
  // reaches the Linux binary through wsl.exe.
  const server = i.wsl
    ? { command: 'wsl.exe', args: ['-e', i.executable, 'mcp'] }
    : { command: i.executable, args: ['mcp'] }
  return JSON.stringify({ mcpServers: { 'local-eml': server } }, null, 2)
})

const CLAUDE_CODE_REMOVE = 'claude mcp remove --scope user local-eml'

// Codex, Grok Build and pi are command-line agents, usually run next to Local
// Eml (inside WSL when it is there), so they start the stdio bridge directly.
// Like the Claude Desktop config, none of these hold the token.
const exe = computed(() => info.value?.executable ?? 'local-eml')
const codexCommand = computed(() => `codex mcp add local-eml -- ${exe.value} mcp`)
const CODEX_REMOVE = 'codex mcp remove local-eml'
const grokCommand = computed(() => `grok mcp add local-eml -- ${exe.value} mcp`)
const GROK_REMOVE = 'grok mcp remove local-eml'
const PI_INSTALL = 'pi install npm:pi-mcp-adapter'
const piConfig = computed(() =>
  JSON.stringify({ mcpServers: { 'local-eml': { command: exe.value, args: ['mcp'] } } }, null, 2),
)

function claudeCodeCommand(tok: string) {
  return `claude mcp add --scope user --transport http local-eml ${info.value?.url ?? ''} --header "Authorization: Bearer ${tok}"`
}

function headerLine(tok: string) {
  return `Authorization: Bearer ${tok}`
}

// Sample prompts to try once an agent is connected. Each lists the tools it
// leads the agent to, so the examples stay tied to what the server exposes.
const prompts: { key: string; tools: string[] }[] = [
  { key: 'find', tools: ['search_emails', 'read_email'] },
  { key: 'thread', tools: ['search_emails', 'get_thread'] },
  { key: 'todo', tools: ['search_emails', 'read_email'] },
  { key: 'invoices', tools: ['list_attachments', 'read_attachment'] },
  { key: 'hwp', tools: ['list_attachments', 'read_attachment'] },
  { key: 'timeline', tools: ['search_emails', 'read_email'] },
  { key: 'person', tools: ['list_contacts', 'search_emails'] },
  { key: 'fuzzy', tools: ['find_person', 'search_emails'] },
]

// legacy: falls back to execCommand when the Clipboard API is unavailable.
const clip = useClipboard({ legacy: true, copiedDuring: 2000 })
const copiedPrompt = ref('')

async function copyPrompt(key: string) {
  try {
    await clip.copy(t(`agents.prompt_${key}`))
    copiedPrompt.value = key
  } catch {
    toast.error(t('auth.copy_failed'))
  }
}
</script>

<template>
  <DesktopOnly>
  <div class="space-y-6">
    <Card class="p-4 sm:p-6 space-y-4">
      <div class="flex items-start justify-between gap-4">
        <div class="space-y-1">
          <h2 class="text-lg font-semibold">{{ t('agents.title') }}</h2>
          <p class="text-sm text-muted-foreground break-keep">
            {{ t('agents.help') }}<br />{{ t('agents.help_example') }}
          </p>
        </div>
        <Switch
          v-model="enabled"
          :disabled="!info || busy"
          :aria-label="t('agents.toggle')"
          class="mt-1"
        />
      </div>

      <div
        role="note"
        class="flex gap-2.5 rounded-sm bg-amber-500/15 p-3 text-sm text-amber-900 dark:text-amber-200 break-keep"
      >
        <ShieldAlert class="h-4 w-4 mt-0.5 shrink-0" aria-hidden="true" />
        <div class="space-y-1">
          <p class="font-medium">{{ t('agents.warning_title') }}</p>
          <p>{{ t('agents.warning_body') }}</p>
        </div>
      </div>

      <ul class="text-sm text-muted-foreground space-y-1 list-disc pl-5 break-keep">
        <li>{{ t('agents.point_readonly') }}</li>
        <li>{{ t('agents.point_local') }}</li>
        <li>{{ t('agents.point_flagged') }}</li>
      </ul>

      <div class="flex items-start justify-between gap-4 border-t border-hairline pt-4">
        <div class="space-y-1">
          <h3 class="text-sm font-medium">{{ t('agents.mask_title') }}</h3>
          <p class="text-sm text-muted-foreground break-keep">{{ t('agents.mask_help') }}</p>
          <p class="text-xs text-muted-foreground break-keep">{{ t('agents.mask_limits') }}</p>
        </div>
        <Switch
          v-model="maskSecrets"
          :disabled="!info || busy"
          :aria-label="t('agents.mask_title')"
          class="mt-1"
          data-testid="mcp-mask-secrets"
        />
      </div>
    </Card>

    <template v-if="info?.enabled">
      <Card class="p-4 sm:p-6 space-y-4">
        <h2 class="text-lg font-semibold">{{ t('agents.setup_title') }}</h2>

        <div role="tablist" class="inline-flex flex-wrap rounded-sm border border-hairline p-0.5 text-sm">
          <button
            v-for="c in clients"
            :key="c"
            type="button"
            role="tab"
            :aria-selected="client === c"
            :class="[
              'px-3 h-7 rounded-[3px] transition-colors',
              client === c ? 'bg-accent text-foreground font-medium' : 'text-muted-foreground hover:text-foreground',
            ]"
            @click="client = c"
          >
            {{ t(`agents.client_${c.replace('-', '_')}`) }}
          </button>
        </div>

        <div v-if="client === 'claude-desktop'" class="space-y-3 text-sm break-keep">
          <p>{{ t('agents.desktop_step') }}</p>
          <CopyBlock :text="desktopConfig" :label="t('agents.client_claude_desktop')" />
          <p class="text-xs text-muted-foreground">{{ t('agents.desktop_note') }}</p>
          <p v-if="info.wsl" class="text-xs text-muted-foreground">{{ t('agents.desktop_wsl') }}</p>
          <p class="text-xs text-muted-foreground">{{ t('agents.desktop_remove') }}</p>
        </div>

        <div v-else-if="client === 'claude-code'" class="space-y-3 text-sm break-keep">
          <p>{{ t('agents.code_step') }}</p>
          <CopyBlock
            :text="claudeCodeCommand(token)"
            :shown="claudeCodeCommand(shownToken)"
            :label="t('agents.client_claude_code')"
          />
          <p class="text-xs text-muted-foreground">{{ t('agents.port_note') }}</p>
          <p class="text-xs text-muted-foreground">{{ t('agents.code_remove') }}</p>
          <CopyBlock :text="CLAUDE_CODE_REMOVE" :label="t('agents.code_remove_label')" />
        </div>

        <div v-else-if="client === 'codex'" class="space-y-3 text-sm break-keep">
          <p>{{ t('agents.codex_step') }}</p>
          <CopyBlock :text="codexCommand" :label="t('agents.client_codex')" />
          <p class="text-xs text-muted-foreground">{{ t('agents.bridge_note') }}</p>
          <p v-if="info.wsl" class="text-xs text-muted-foreground">{{ t('agents.cli_wsl') }}</p>
          <p class="text-xs text-muted-foreground">{{ t('agents.code_remove') }}</p>
          <CopyBlock :text="CODEX_REMOVE" :label="t('agents.code_remove_label')" />
        </div>

        <div v-else-if="client === 'grok'" class="space-y-3 text-sm break-keep">
          <p>{{ t('agents.grok_step') }}</p>
          <CopyBlock :text="grokCommand" :label="t('agents.client_grok')" />
          <p class="text-xs text-muted-foreground">{{ t('agents.bridge_note') }}</p>
          <p v-if="info.wsl" class="text-xs text-muted-foreground">{{ t('agents.cli_wsl') }}</p>
          <p class="text-xs text-muted-foreground">{{ t('agents.code_remove') }}</p>
          <CopyBlock :text="GROK_REMOVE" :label="t('agents.code_remove_label')" />
        </div>

        <div v-else-if="client === 'pi'" class="space-y-3 text-sm break-keep">
          <p>{{ t('agents.pi_step') }}</p>
          <CopyBlock :text="PI_INSTALL" />
          <p>{{ t('agents.pi_config') }}</p>
          <CopyBlock :text="piConfig" :label="t('agents.client_pi')" />
          <p class="text-xs text-muted-foreground">{{ t('agents.bridge_note') }}</p>
          <p v-if="info.wsl" class="text-xs text-muted-foreground">{{ t('agents.cli_wsl') }}</p>
          <p class="text-xs text-muted-foreground">{{ t('agents.pi_remove') }}</p>
        </div>

        <div v-else class="space-y-3 text-sm break-keep">
          <p>{{ t('agents.other_http') }}</p>
          <CopyBlock :text="info.url" :label="t('agents.url')" />
          <CopyBlock :text="headerLine(token)" :shown="headerLine(shownToken)" :label="t('agents.token')" />
          <p>{{ t('agents.other_stdio') }}</p>
          <CopyBlock :text="(info.wsl ? `wsl.exe -e ${info.executable}` : info.executable) + ' mcp'" />
          <p class="text-xs text-muted-foreground">{{ t('agents.port_note') }}</p>
          <p class="text-xs text-muted-foreground">{{ t('agents.other_remove') }}</p>
        </div>
      </Card>

      <Card class="p-4 sm:p-6 space-y-3">
        <div class="space-y-1">
          <h2 class="text-lg font-semibold">{{ t('agents.prompts_title') }}</h2>
          <p class="text-sm text-muted-foreground break-keep">{{ t('agents.prompts_help') }}</p>
        </div>
        <ul class="divide-y divide-hairline" data-testid="mcp-prompts">
          <li v-for="p in prompts" :key="p.key" class="flex items-start gap-3 py-3 first:pt-1 last:pb-0">
            <div class="flex-1 min-w-0 space-y-1.5">
              <p class="text-sm break-keep">“{{ t(`agents.prompt_${p.key}`) }}”</p>
              <div class="flex flex-wrap gap-1.5">
                <span
                  v-for="tool in p.tools"
                  :key="tool"
                  class="rounded-sm bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground"
                >{{ tool }}</span>
              </div>
            </div>
            <button
              type="button"
              class="shrink-0 inline-flex items-center gap-1.5 h-7 px-2.5 rounded-sm border border-hairline
                bg-background text-xs text-foreground hover:bg-accent focus-visible:outline-none focus-visible:ring-2
                focus-visible:ring-ring"
              :aria-label="t('agents.prompts_copy')"
              @click="copyPrompt(p.key)"
            >
              <Check v-if="clip.copied.value && copiedPrompt === p.key" class="h-3.5 w-3.5" aria-hidden="true" />
              <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
              <span aria-live="polite">
                {{ clip.copied.value && copiedPrompt === p.key ? t('auth.copied') : t('auth.copy') }}
              </span>
            </button>
          </li>
        </ul>
      </Card>

      <Card class="p-4 sm:p-6 space-y-3">
        <h2 class="text-lg font-semibold">{{ t('agents.token_title') }}</h2>
        <p class="text-sm text-muted-foreground break-keep">{{ t('agents.token_help') }}</p>
        <div class="flex flex-wrap items-center gap-2">
          <code class="flex-1 min-w-0 truncate rounded-sm bg-muted px-3 py-2 font-mono text-xs" data-testid="mcp-token">
            {{ shownToken }}
          </code>
          <Button variant="outline" size="sm" :aria-pressed="reveal" @click="reveal = !reveal">
            <EyeOff v-if="reveal" class="h-3.5 w-3.5 mr-1.5" aria-hidden="true" />
            <Eye v-else class="h-3.5 w-3.5 mr-1.5" aria-hidden="true" />
            {{ reveal ? t('agents.hide') : t('agents.show') }}
          </Button>
          <Button variant="outline" size="sm" :disabled="busy" @click="confirmRotate = true">
            {{ t('agents.rotate') }}
          </Button>
        </div>
      </Card>

      <Card class="p-4 sm:p-6 space-y-3">
        <h2 class="text-lg font-semibold">{{ t('agents.tools_title') }}</h2>
        <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
          <template v-for="name in info.tools" :key="name">
            <dt class="font-mono text-xs pt-0.5">{{ name }}</dt>
            <dd class="text-muted-foreground break-keep">{{ t(`agents.tool_${name}`) }}</dd>
          </template>
        </dl>
      </Card>
    </template>

    <ConfirmDialog
      v-model:open="confirmOn"
      :title="t('agents.confirm_title')"
      :description="t('agents.confirm_body')"
      :confirm-label="t('agents.confirm_on')"
      :cancel-label="t('agents.cancel')"
      @confirm="apply(true)"
    />
    <ConfirmDialog
      v-model:open="confirmUnmask"
      :title="t('agents.unmask_title')"
      :description="t('agents.unmask_body')"
      :confirm-label="t('agents.unmask_confirm')"
      :cancel-label="t('agents.cancel')"
      destructive
      @confirm="applyMask(false)"
    />
    <ConfirmDialog
      v-model:open="confirmRotate"
      :title="t('agents.rotate_title')"
      :description="t('agents.rotate_body')"
      :confirm-label="t('agents.rotate')"
      :cancel-label="t('agents.cancel')"
      destructive
      @confirm="rotate"
    />
  </div>
  </DesktopOnly>
</template>
