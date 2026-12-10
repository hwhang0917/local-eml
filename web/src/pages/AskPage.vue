<script lang="ts">
import { ref as moduleRef } from 'vue'
import type { AISource } from '@/lib/api'

// Ask questions about the archive; a model in Ollama on this computer answers
// by calling the same read-only tools AI agents get. The conversation lives
// only in this tab, kept here outside setup so opening a cited email and coming
// back doesn't lose it.

export interface Step {
  tool: string
  args?: Record<string, unknown>
}

export interface Turn {
  question: string
  answer: string
  steps: Step[]
  sources: AISource[]
  error?: string
  stopped?: boolean
  pending: boolean
}

const turns = moduleRef<Turn[]>([])
</script>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRouter } from 'vue-router'
import { Cpu, Lock, Mail, Search, Send, Square, SquarePen } from '@lucide/vue'
import { api, type AIChatMessage, type AIInfo } from '@/lib/api'
import { renderAnswer } from '@/lib/aiRender'
import { formatDateCompact } from '@/lib/format'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import DesktopOnly from '@/components/DesktopOnly.vue'


const { t } = useI18n()
const router = useRouter()
const info = ref<AIInfo | null>(null)
const loadError = ref('')
const draft = ref('')
const running = ref<AbortController | null>(null)
const scroller = ref<HTMLElement | null>(null)
const input = ref<HTMLTextAreaElement | null>(null)

onMounted(async () => {
  try {
    info.value = await api.getAI()
  } catch (e) {
    loadError.value = String(e)
  }
  input.value?.focus()
})

const ready = computed(() => info.value?.enabled === true && info.value.model !== '')

const examples = computed(() => [t('ask.example_1'), t('ask.example_2'), t('ask.example_3')])

function history(upTo: number): AIChatMessage[] {
  const out: AIChatMessage[] = []
  for (const turn of turns.value.slice(0, upTo)) {
    if (turn.error || !turn.answer) continue
    out.push({ role: 'user', content: turn.question }, { role: 'assistant', content: turn.answer })
  }
  return out
}

async function scrollDown() {
  await nextTick()
  const el = scroller.value
  if (el) el.scrollTop = el.scrollHeight
}

async function ask(text?: string) {
  const question = (text ?? draft.value).trim()
  if (!question || running.value) return
  draft.value = ''
  const messages = [...history(turns.value.length), { role: 'user' as const, content: question }]
  turns.value.push({ question, answer: '', steps: [], sources: [], pending: true })
  const turn = turns.value[turns.value.length - 1]
  const ctl = new AbortController()
  running.value = ctl
  void scrollDown()
  try {
    await api.askAI(
      messages,
      (e) => {
        switch (e.type) {
          case 'text':
            turn.answer += e.text
            break
          case 'tool':
            turn.steps.push({ tool: e.tool, args: e.args })
            break
          case 'sources':
            turn.sources.push(...e.sources)
            break
          case 'error':
            turn.error = e.text
            break
        }
        void scrollDown()
      },
      ctl.signal,
    )
  } catch (e) {
    if (ctl.signal.aborted) turn.stopped = true
    else turn.error = String(e).replace(/^\d+ [^:]*: /, '')
  } finally {
    turn.pending = false
    running.value = null
    void nextTick(() => input.value?.focus())
  }
}

function stop() {
  running.value?.abort()
}

function newChat() {
  stop()
  turns.value = []
  input.value?.focus()
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    void ask()
  }
}

// Links in an answer point at messages; open them in the app.
function onAnswerClick(e: MouseEvent) {
  const a = (e.target as HTMLElement).closest('a[data-email]') as HTMLAnchorElement | null
  if (!a || e.ctrlKey || e.metaKey || e.shiftKey || e.button !== 0) return
  e.preventDefault()
  void router.push({ name: 'viewer', params: { sha: a.dataset.email } })
}

function subjectOf(turn: Turn, id: unknown): string {
  return turn.sources.find((s) => s.id === id)?.subject || t('ask.a_message')
}

function stepLabel(turn: Turn, s: Step): string {
  const a = s.args ?? {}
  switch (s.tool) {
    case 'search_emails':
      return a.query ? t('ask.step.search', { q: String(a.query) }) : t('ask.step.search_all')
    case 'read_email':
      return t('ask.step.read', { subject: subjectOf(turn, a.id) })
    case 'get_thread':
      return t('ask.step.thread', { subject: subjectOf(turn, a.id) })
    case 'list_attachments':
      return t('ask.step.attachments')
    case 'read_attachment':
      return t('ask.step.read_attachment')
    case 'list_contacts':
      return t('ask.step.contacts')
    case 'get_contact':
      return t('ask.step.contact', { address: String(a.address ?? '') })
    default:
      return s.tool
  }
}
</script>

<template>
  <DesktopOnly>
  <div class="mx-auto flex h-[calc(100vh-10rem)] max-w-3xl flex-col gap-4">
    <div class="flex items-center justify-between gap-3">
      <div class="min-w-0">
        <h1 class="text-xl font-semibold">{{ t('ask.title') }}</h1>
        <p v-if="ready" class="flex items-center gap-1.5 text-xs text-muted-foreground">
          <Lock class="h-3 w-3" aria-hidden="true" />
          <span class="truncate">{{ t('ask.local_badge', { model: info?.model }) }}</span>
        </p>
      </div>
      <Button v-if="turns.length" variant="outline" size="sm" data-testid="ask-new" @click="newChat">
        <SquarePen class="h-4 w-4" />{{ t('ask.new_chat') }}
      </Button>
    </div>

    <Card v-if="info && !ready" class="p-6 space-y-3">
      <h2 class="text-lg font-semibold">{{ t('ask.setup_title') }}</h2>
      <p class="text-sm text-muted-foreground break-keep">{{ t('ask.setup_help') }}</p>
      <RouterLink :to="{ name: 'settings-ai' }"><Button>{{ t('ask.setup_go') }}</Button></RouterLink>
    </Card>
    <p v-else-if="loadError" class="text-sm text-red-600">{{ loadError }}</p>

    <template v-if="ready">
      <div ref="scroller" class="flex-1 space-y-6 overflow-y-auto pr-1" data-testid="ask-log">
        <div v-if="!turns.length" class="space-y-3 pt-6 text-center">
          <Cpu class="mx-auto h-8 w-8 text-muted-foreground" aria-hidden="true" />
          <p class="text-sm text-muted-foreground break-keep">{{ t('ask.empty') }}</p>
          <div class="flex flex-wrap justify-center gap-2">
            <button
              v-for="ex in examples"
              :key="ex"
              class="rounded-full border border-hairline px-3 py-1.5 text-sm hover:bg-muted"
              @click="ask(ex)"
            >
              {{ ex }}
            </button>
          </div>
        </div>

        <div v-for="(turn, i) in turns" :key="i" class="space-y-3">
          <div class="flex justify-end">
            <p class="max-w-[85%] whitespace-pre-wrap rounded-2xl bg-primary px-4 py-2 text-sm text-primary-foreground break-keep">
              {{ turn.question }}
            </p>
          </div>

          <ul v-if="turn.steps.length" class="space-y-1 text-xs text-muted-foreground">
            <li v-for="(s, j) in turn.steps" :key="j" class="flex items-center gap-1.5">
              <Search v-if="s.tool === 'search_emails'" class="h-3 w-3 shrink-0" aria-hidden="true" />
              <Mail v-else class="h-3 w-3 shrink-0" aria-hidden="true" />
              <span class="truncate">{{ stepLabel(turn, s) }}</span>
            </li>
          </ul>

          <div
            v-if="turn.answer"
            class="ai-answer text-sm leading-relaxed break-keep"
            data-testid="ask-answer"
            @click="onAnswerClick"
            v-html="renderAnswer(turn.answer)"
          />
          <p v-else-if="turn.pending" class="animate-pulse text-sm text-muted-foreground">
            {{ turn.steps.length ? t('ask.reading') : t('ask.thinking') }}
          </p>
          <p v-if="turn.error" class="rounded-sm bg-red-500/10 p-3 text-sm text-red-700 dark:text-red-300 break-keep">
            {{ turn.error }}
          </p>
          <p v-if="turn.stopped" class="text-xs text-muted-foreground">{{ t('ask.stopped') }}</p>

          <div v-if="turn.sources.length && !turn.pending" class="space-y-1">
            <p class="text-xs font-medium text-muted-foreground">{{ t('ask.sources', { n: turn.sources.length }) }}</p>
            <div class="flex flex-wrap gap-1.5">
              <RouterLink
                v-for="s in turn.sources.slice(0, 8)"
                :key="s.id"
                :to="{ name: 'viewer', params: { sha: s.id } }"
                class="max-w-full truncate rounded-full border border-hairline px-2.5 py-1 text-xs hover:bg-muted"
                :title="[s.from, s.date].filter(Boolean).join(' · ')"
              >
                {{ s.subject || t('ask.a_message') }}
                <span v-if="s.date" class="text-muted-foreground"> · {{ formatDateCompact(s.date) }}</span>
              </RouterLink>
            </div>
          </div>
        </div>
      </div>

      <form class="flex items-end gap-2" @submit.prevent="ask()">
        <textarea
          ref="input"
          v-model="draft"
          rows="2"
          :placeholder="t('ask.placeholder')"
          class="min-h-[2.75rem] flex-1 resize-none rounded-2xl border border-hairline bg-background px-4 py-2.5 text-sm placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          data-testid="ask-input"
          @keydown="onKey"
        />
        <Button v-if="running" type="button" variant="outline" :aria-label="t('ask.stop')" @click="stop">
          <Square class="h-4 w-4" />{{ t('ask.stop') }}
        </Button>
        <Button v-else type="submit" :disabled="!draft.trim()" :aria-label="t('ask.send')" data-testid="ask-send">
          <Send class="h-4 w-4" />
        </Button>
      </form>
      <p class="-mt-2 text-center text-xs text-muted-foreground break-keep">{{ t('ask.disclaimer') }}</p>
    </template>
  </div>
  </DesktopOnly>
</template>

<style scoped>
.ai-answer :deep(p) { margin: 0.5rem 0; }
.ai-answer :deep(ul) { list-style: disc; padding-left: 1.25rem; margin: 0.5rem 0; }
.ai-answer :deep(ol) { list-style: decimal; padding-left: 1.25rem; margin: 0.5rem 0; }
.ai-answer :deep(li) { margin: 0.15rem 0; }
.ai-answer :deep(a) { text-decoration: underline; text-underline-offset: 2px; }
.ai-answer :deep(code) { font-family: ui-monospace, monospace; font-size: 0.85em; }
.ai-answer :deep(pre) { overflow-x: auto; padding: 0.5rem; border-radius: 4px; background: var(--color-muted); }
.ai-answer :deep(h1), .ai-answer :deep(h2), .ai-answer :deep(h3) { font-weight: 600; margin: 0.75rem 0 0.25rem; }
.ai-answer :deep(table) { border-collapse: collapse; margin: 0.5rem 0; }
.ai-answer :deep(th), .ai-answer :deep(td) { border: 1px solid var(--color-hairline); padding: 0.25rem 0.5rem; }
.ai-answer :deep(blockquote) { border-left: 3px solid var(--color-hairline); padding-left: 0.75rem; color: var(--color-muted-foreground); }
</style>
