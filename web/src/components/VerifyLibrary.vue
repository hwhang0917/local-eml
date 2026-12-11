<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { ShieldCheck, CheckCircle2, AlertTriangle, BookOpen, CircleHelp } from '@lucide/vue'
import { docsUrl } from '@/lib/app'
import { formatDate } from '@/lib/format'
import { useIntegrity } from '@/composables/useIntegrity'
import Button from '@/components/ui/Button.vue'

const { t, locale } = useI18n()
const { status, load, verify } = useIntegrity()

onMounted(() => {
  load().catch(() => {})
})

const legendOpen = ref(false)
const STATUSES = ['changed', 'missing', 'unreadable'] as const
const badgeClass = (s: string) =>
  s === 'changed' ? 'bg-red-500/10 text-red-600 dark:text-red-400' : 'bg-amber-500/10 text-amber-700 dark:text-amber-400'

const num = (n: number) => n.toLocaleString(locale.value)
const running = computed(() => !!status.value?.running)
const last = computed(() => status.value?.last ?? null)
const ok = computed(() => {
  const l = last.value
  return !!l && l.changed === 0 && l.missing === 0 && l.unreadable === 0
})
const bad = computed(() => {
  const l = last.value
  return l ? l.changed + l.missing + l.unreadable : 0
})
const percent = computed(() => {
  const s = status.value
  return s && s.total > 0 ? Math.round((s.done / s.total) * 100) : 0
})

function took(startISO: string, endISO: string): string {
  const ms = Math.max(0, new Date(endISO).getTime() - new Date(startISO).getTime())
  if (ms < 1000) return `${ms} ms`
  const s = Math.round(ms / 1000)
  return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${s % 60} s`
}

async function run() {
  try {
    const st = await verify()
    const l = st?.last
    if (!l) return
    const summary = t('integrity.summary', { ok: num(l.unchanged), total: num(l.total) })
    if (l.changed + l.missing + l.unreadable === 0) toast.success(t('integrity.done_ok'), { description: summary })
    else toast.error(t('integrity.done_bad'), { description: summary })
  } catch (e) {
    toast.error(t('integrity.error'), { description: String(e) })
  }
}
</script>

<template>
  <div class="space-y-2" data-testid="verify-library">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
      <h3 class="text-sm font-medium">{{ t('integrity.title') }}</h3>
      <Button size="sm" variant="outline" :disabled="running" data-testid="verify-library-run" @click="run">
        <ShieldCheck class="h-3.5 w-3.5" :class="running ? 'animate-pulse' : ''" />
        <span class="ml-1.5">{{
          running ? t('integrity.running', { done: num(status?.done ?? 0), total: num(status?.total ?? 0) }) : t('integrity.verify')
        }}</span>
      </Button>
    </div>
    <div class="text-xs text-muted-foreground space-y-0.5">
      <p>{{ t('integrity.help_1') }}</p>
      <p>{{ t('integrity.help_2') }}</p>
      <p>{{ t('integrity.help_3') }}</p>
      <a
        :href="docsUrl(locale) + 'read-only'"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-1 pt-1 text-primary hover:underline"
      ><BookOpen class="h-3 w-3" />{{ t('integrity.docs') }}</a>
    </div>

    <div v-if="running" class="h-1.5 w-full max-w-md rounded-full bg-muted overflow-hidden">
      <div class="h-full bg-primary transition-[width]" :style="{ width: percent + '%' }" />
    </div>

    <div v-else-if="last" class="text-sm space-y-2" data-testid="verify-library-result">
      <div class="flex items-center gap-2">
        <CheckCircle2 v-if="ok" class="h-4 w-4 text-emerald-500 shrink-0" />
        <AlertTriangle v-else class="h-4 w-4 text-amber-500 shrink-0" />
        <span class="font-medium">{{ t('integrity.summary', { ok: num(last.unchanged), total: num(last.total) }) }}</span>
        <span v-if="!ok" class="text-muted-foreground">
          {{ [
            last.changed ? t('integrity.changed', { n: num(last.changed) }, last.changed) : '',
            last.missing ? t('integrity.missing', { n: num(last.missing) }, last.missing) : '',
            last.unreadable ? t('integrity.unreadable', { n: num(last.unreadable) }, last.unreadable) : '',
          ].filter(Boolean).join(' · ') }}
        </span>
        <button
          v-if="!ok"
          type="button"
          class="text-muted-foreground hover:text-foreground"
          :title="t('integrity.legend.toggle')"
          :aria-label="t('integrity.legend.toggle')"
          :aria-expanded="legendOpen"
          data-testid="verify-library-legend-toggle"
          @click="legendOpen = !legendOpen"
        >
          <CircleHelp class="h-4 w-4" />
        </button>
      </div>
      <p class="text-xs text-muted-foreground">
        {{ t('integrity.checked', { when: formatDate(last.finished_at), took: took(last.started_at, last.finished_at) }) }}
      </p>
      <p v-if="last.cancelled" class="text-xs text-amber-600 dark:text-amber-400">{{ t('integrity.cancelled') }}</p>

      <template v-if="!ok">
        <div v-if="legendOpen" class="rounded-md bg-muted/50 p-3 text-xs space-y-1.5" data-testid="verify-library-legend">
          <div v-for="st in STATUSES" :key="st" class="flex items-start gap-2">
            <span class="shrink-0 rounded px-1.5 py-0.5 font-medium" :class="badgeClass(st)">{{ t(`integrity.status.${st}`) }}</span>
            <span class="text-muted-foreground pt-0.5">{{ t(`integrity.legend.${st}`) }}</span>
          </div>
          <p class="pt-1">{{ t('integrity.legend.fix') }}</p>
        </div>
        <ul class="max-h-64 overflow-auto rounded-md border border-border divide-y divide-border text-xs">
          <li v-for="p in last.problems" :key="p.sha256" class="flex items-center gap-2 px-3 py-1.5">
            <span
              class="shrink-0 rounded px-1.5 py-0.5 font-medium"
              :class="badgeClass(p.status)"
            >{{ t(`integrity.status.${p.status}`) }}</span>
            <router-link
              :to="{ name: 'viewer', params: { sha: p.sha256 } }"
              class="truncate hover:underline"
              :title="p.error || p.sha256"
            >{{ p.subject || t('integrity.no_subject') }}</router-link>
            <span class="ml-auto shrink-0 truncate max-w-[12rem] text-muted-foreground">{{ p.from }}</span>
          </li>
        </ul>
        <p v-if="bad > last.problems.length" class="text-xs text-muted-foreground">
          {{ t('integrity.more', { n: num(bad - last.problems.length) }) }}
        </p>
      </template>
    </div>

    <p v-else-if="status" class="text-xs text-muted-foreground">{{ t('integrity.never') }}</p>
  </div>
</template>
