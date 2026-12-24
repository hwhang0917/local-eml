<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { BookOpen, Bug, RefreshCw, Download, CheckCircle2, AlertCircle } from '@lucide/vue'
import { Github } from '@/lib/icons'
import { APP_VERSION } from '@/version'
import { REPO_URL, docsUrl } from '@/lib/app'
import { API_ROOT, UNKERNEL } from '@/lib/base'
import { formatDateAbsolute } from '@/lib/format'
import { useSession } from '@/composables/useSession'
import { useUpdate } from '@/composables/useUpdate'
import type { UpdateProgress } from '@/lib/api'
import Switch from '@/components/ui/Switch.vue'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import CopyBlock from '@/components/CopyBlock.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import DesktopOnly from '@/components/DesktopOnly.vue'
import NeedsNetwork from '@/components/NeedsNetwork.vue'
import AttributionsCard from './AttributionsCard.vue'

const { t, locale } = useI18n()
const origin = window.location.origin

const {
  status: update,
  checking,
  checkError,
  notice,
  progress,
  installing,
  restarting,
  check,
  install,
  saveNotice,
} = useUpdate()
const confirmOpen = ref(false)

async function refreshUpdate(force = false) {
  await check(force)
  if (checkError.value) toast.error(t('settings.update_check_error'), { description: String(checkError.value) })
}

function onInstallFailed(err: string) {
  toast.error(t('settings.update_install_error'), { description: err })
}

function failureText(p: UpdateProgress) {
  if (p.code === 'unreadable_signature') return t('settings.update_unreadable')
  return t('settings.update_progress.failed', { err: p.error ?? '' })
}

async function installUpdate() {
  if (!update.value?.has_update || !update.value.can_install) return
  try {
    await install((p) => onInstallFailed(failureText(p)))
  } catch (e) {
    onInstallFailed(String(e))
  }
}

const mb = (bytes: number) => (bytes / 1_048_576).toLocaleString(locale.value, { maximumFractionDigits: 1, minimumFractionDigits: 1 })

// The bar fills with the download; the steps after it (checksum, swap,
// restart) are quick, so they show as a full bar with a moving stripe.
const progressView = computed(() => {
  const p = progress.value
  if (!p || (!installing.value && p.phase !== 'failed')) return null
  const phase = restarting.value ? 'restarting' : p.phase
  const pct = p.size > 0 ? Math.min(100, Math.round((p.received / p.size) * 100)) : 0
  const determinate = phase === 'downloading'
  let label: string
  switch (phase) {
    case 'downloading':
      label = t('settings.update_progress.downloading', { got: mb(p.received), size: mb(p.size), pct })
      break
    case 'failed':
      label = failureText(p)
      break
    default:
      label = t(`settings.update_progress.${phase}`)
  }
  const help = phase === 'failed' && p.code === 'unreadable_signature'
    ? docsUrl(locale.value) + 'install#update-not-checked'
    : ''
  return { phase, pct, determinate, label, help, to: p.to || update.value?.latest || '' }
})

const autoCheck = computed({
  get: () => notice.value?.auto_check ?? true,
  set: (on: boolean) => {
    if (notice.value) void saveNotice({ ...notice.value, auto_check: on })
  },
})

const { session, isDemo, isWebApp, isOffline, ready } = useSession()

// Shown next to the version, so a build of main between releases (the demo
// and the web app redeploy on every merge) can be told apart.
const build = computed(() => {
  const b = session.value?.build
  const commit = b?.commit ?? ''
  const date = b?.date ? new Date(b.date) : null
  const valid = date != null && !isNaN(date.getTime())
  return {
    commit,
    short: commit.slice(0, 7),
    url: commit ? `${REPO_URL}/commit/${commit}` : '',
    date: valid ? date.toLocaleDateString(locale.value, { dateStyle: 'medium' }) : '',
    dateLong: valid ? formatDateAbsolute(b!.date) : '',
  }
})
// The demo has no network to check for updates over, and Offline mode means
// not even this page asks GitHub.
onMounted(async () => {
  await ready
  if (!isDemo.value && !isOffline.value) void refreshUpdate(false)
})


const latestLabel = computed(() => {
  const u = update.value
  if (!u) return ''
  if (u.error || !u.latest) return t('settings.update_check_unavailable')
  return u.latest
})
</script>

<template>
  <div class="space-y-6">
  <Card class="p-4 sm:p-6 space-y-4">
    <h2 class="text-lg font-semibold">{{ t('settings.section.about') }}</h2>
    <dl class="text-sm grid grid-cols-[7rem_minmax(0,1fr)] sm:grid-cols-[10rem_minmax(0,1fr)] gap-y-2 [&_dd]:break-words [&_code]:break-all">
      <dt class="text-muted-foreground">{{ t('settings.version') }}</dt>
      <dd>
        v{{ APP_VERSION }}<template v-if="build.short"> · <a
          :href="build.url"
          :title="build.commit"
          target="_blank"
          rel="noopener noreferrer"
          class="font-mono text-primary hover:underline"
        >{{ build.short }}</a></template><template v-if="build.date"> · <time
          :datetime="session?.build?.date"
          :title="build.dateLong"
        >{{ build.date }}</time></template>
      </dd>
      <dt class="text-muted-foreground">{{ t('settings.server') }}</dt>
      <!-- In the web version the server runs inside this tab (unkernel), not
           at the site that served the page. -->
      <dd v-if="isDemo">
        {{ t('settings.server_web') }}
        (<a :href="UNKERNEL.url" target="_blank" rel="noopener noreferrer" class="text-primary hover:underline">{{ UNKERNEL.name }}</a>)
      </dd>
      <dd v-else><code>{{ origin }}</code></dd>
      <dt class="text-muted-foreground">{{ t('settings.license') }}</dt>
      <dd>
        <a
          :href="`${API_ROOT}/LICENSE.txt`"
          target="_blank"
          rel="noopener noreferrer"
          class="text-primary hover:underline"
        >GNU General Public License v3.0</a>
      </dd>
    </dl>
    <p class="text-xs text-muted-foreground">{{ t('settings.license_notice') }}</p>
    <p class="text-xs text-muted-foreground">
      {{ isWebApp ? t('settings.data_location_web') : isDemo ? t('settings.data_location_demo') : t('settings.data_location', { path: '~/.local-eml/' }) }}
    </p>
    <div class="flex flex-wrap gap-x-5 gap-y-2">
      <a
        :href="docsUrl(locale)"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-2 text-sm text-primary hover:underline"
      >
        <BookOpen class="h-4 w-4" />
        {{ t('settings.docs') }}
      </a>
      <a
        :href="REPO_URL"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-2 text-sm text-primary hover:underline"
      >
        <Github class="h-4 w-4" />
        {{ t('settings.github') }}
      </a>
      <a
        :href="`${REPO_URL}/issues/new?template=bug_report.yml`"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-2 text-sm text-primary hover:underline"
      >
        <Bug class="h-4 w-4" />
        {{ t('settings.report_issue') }}
      </a>
    </div>

    <hr class="border-border" />

    <DesktopOnly>
    <NeedsNetwork>
    <div id="update" class="space-y-3 scroll-mt-20">
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <h3 class="text-sm font-medium">{{ t('settings.update_section') }}</h3>
        <Button size="sm" variant="outline" :disabled="checking" @click="refreshUpdate(true)">
          <RefreshCw class="h-3.5 w-3.5" :class="checking ? 'animate-spin' : ''" />
          <span class="ml-1.5">{{ checking ? t('settings.update_checking') : t('settings.update_check') }}</span>
        </Button>
      </div>

      <div v-if="update" class="text-sm space-y-2">
        <div class="flex items-center gap-2">
          <span class="text-muted-foreground">{{ t('settings.update_latest') }}</span>
          <span>{{ latestLabel }}</span>
          <a v-if="update.release_url" :href="update.release_url" target="_blank"
             rel="noopener noreferrer" class="text-xs text-primary hover:underline">
            {{ t('settings.update_release_notes') }}
          </a>
        </div>

        <div v-if="update.managed_by" class="space-y-1.5" data-testid="update-managed">
          <p class="text-xs text-muted-foreground">
            {{ t('settings.update_managed', { manager: t(`settings.update_manager.${update.managed_by}`) }) }}
            {{ update.update_command ? t('settings.update_managed_command') : t('settings.update_managed_no_command') }}
          </p>
          <CopyBlock v-if="update.update_command" :text="update.update_command" />
        </div>

        <div v-if="update.has_update" class="rounded-md bg-accent/50 p-3 space-y-3" data-testid="update-available">
          <div class="flex items-center gap-3">
            <Download class="h-4 w-4 text-primary shrink-0" />
            <div class="flex-1 min-w-0 text-sm">
              <p>{{ t('settings.update_available', { latest: update.latest }) }}</p>
              <p v-if="!update.can_install && update.install_note && !update.managed_by"
                 class="text-xs text-muted-foreground mt-1">
                {{ update.install_note }}
              </p>
            </div>
            <Button
              v-if="update.can_install && !installing"
              size="sm"
              @click="confirmOpen = true"
            >
              {{ progressView?.phase === 'failed' ? t('settings.update_retry') : t('settings.update_install') }}
            </Button>
          </div>
          <div v-if="progressView" class="space-y-1.5" data-testid="update-progress">
            <div
              class="h-2 w-full overflow-hidden rounded-full bg-muted"
              role="progressbar"
              :aria-label="t('settings.update_progress.label', { to: progressView.to })"
              :aria-valuenow="progressView.determinate ? progressView.pct : undefined"
              aria-valuemin="0"
              aria-valuemax="100"
            >
              <div
                v-if="progressView.phase === 'failed'"
                class="h-full w-full bg-destructive/60"
              />
              <div
                v-else-if="progressView.determinate"
                class="h-full bg-primary transition-[width] duration-300"
                :style="{ width: progressView.pct + '%' }"
              />
              <div v-else class="h-full w-full bg-primary update-progress-stripes" />
            </div>
            <p
              class="text-xs break-keep"
              :class="progressView.phase === 'failed' ? 'text-destructive' : 'text-muted-foreground'"
              aria-live="polite"
            >
              {{ progressView.label }}
            </p>
            <a
              v-if="progressView.help"
              :href="progressView.help"
              target="_blank"
              rel="noopener noreferrer"
              class="inline-block text-xs underline underline-offset-2 break-keep"
              data-testid="update-help"
            >
              {{ t('settings.update_unreadable_help') }}
            </a>
          </div>
          <ConfirmDialog
            v-model:open="confirmOpen"
            :title="t('settings.update_confirm_title', { to: update.latest })"
            :description="t('settings.update_confirm', { from: update.current, to: update.latest })"
            :confirm-label="t('settings.update_install')"
            :cancel-label="t('settings.update_cancel')"
            @confirm="installUpdate"
          />
        </div>

        <div v-else-if="update.error"
             class="flex items-center gap-2 text-sm text-muted-foreground">
          <AlertCircle class="h-4 w-4 text-amber-500" />
          <span>{{ t('settings.update_check_failed', { err: update.error }) }}</span>
        </div>

        <div v-else-if="update.latest"
             class="flex items-center gap-2 text-sm text-muted-foreground">
          <CheckCircle2 class="h-4 w-4 text-emerald-500" />
          <span>{{ t('settings.update_uptodate') }}</span>
        </div>
      </div>

      <div v-if="notice" class="flex items-start justify-between gap-4 pt-1">
        <div class="space-y-1">
          <p class="text-sm">{{ t('settings.update_auto_check') }}</p>
          <p class="text-xs text-muted-foreground break-keep">{{ t('settings.update_auto_check_help') }}</p>
          <p v-if="notice.skipped && notice.skipped === update?.latest" class="text-xs text-muted-foreground">
            {{ t('settings.update_skipped', { v: notice.skipped }) }}
            <button
              type="button"
              class="ml-1 text-primary hover:underline"
              @click="saveNotice({ ...notice, skipped: undefined })"
            >
              {{ t('settings.update_unskip') }}
            </button>
          </p>
        </div>
        <Switch
          v-model="autoCheck"
          :aria-label="t('settings.update_auto_check')"
          class="mt-0.5"
          data-testid="update-auto-check"
        />
      </div>
    </div>
    </NeedsNetwork>
    </DesktopOnly>
  </Card>

  <!-- Was its own page; /settings/attributions lands here. -->
  <AttributionsCard id="attributions" class="scroll-mt-20" />
  </div>
</template>
