<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { BookOpen, Bug, RefreshCw, Download, CheckCircle2, AlertCircle, FolderSync } from '@lucide/vue'
import { Github } from '@/lib/icons'
import { APP_VERSION } from '@/version'
import { REPO_URL, docsUrl } from '@/lib/app'
import { API_ROOT, UNKERNEL } from '@/lib/base'
import { api, type UpdateStatus } from '@/lib/api'
import { useResync } from '@/composables/useResync'
import { useSession } from '@/composables/useSession'
import { expectRestart } from '@/composables/useHealth'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import CopyBlock from '@/components/CopyBlock.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import DesktopOnly from '@/components/DesktopOnly.vue'
import NeedsNetwork from '@/components/NeedsNetwork.vue'
import VerifyLibrary from '@/components/VerifyLibrary.vue'

const { t, locale } = useI18n()
const origin = window.location.origin

const update = ref<UpdateStatus | null>(null)
const checking = ref(false)
const installing = ref(false)
const confirmOpen = ref(false)

async function refreshUpdate(force = false) {
  checking.value = true
  try {
    update.value = await api.checkUpdate(force)
  } catch (e) {
    toast.error(t('settings.update_check_error'), { description: String(e) })
  } finally {
    checking.value = false
  }
}

async function installUpdate() {
  if (!update.value?.has_update || !update.value.can_install) return
  installing.value = true
  try {
    await api.installUpdate()
    toast.success(t('settings.update_restarting'))
    // Server is exiting. useHealth polls fast until the service manager
    // respawns us on the new binary, then reloads the page onto its assets.
    expectRestart()
  } catch (e) {
    toast.error(t('settings.update_install_error'), { description: String(e) })
    installing.value = false
  }
}

const { isDemo, isWebApp, isOffline, ready } = useSession()
// The demo has no network to check for updates over, and Offline mode means
// not even this page asks GitHub.
onMounted(async () => {
  await ready
  if (!isDemo.value && !isOffline.value) void refreshUpdate(false)
})

// Shared state: the rescan keeps running (and the button stays disabled) when
// the user leaves this page and comes back mid-job.
const { running: resyncing, start: startResync } = useResync()

async function resyncLibrary() {
  try {
    const st = await startResync()
    if (!st) return // already running elsewhere
    const summary = t('import.toast_summary', {
      processed: st.processed, dup: st.duplicates, err: st.errors,
    })
    if (st.status === 'done' && st.errors === 0) {
      toast.success(t('settings.resync_done'), { description: summary })
    } else {
      toast.error(t('settings.resync_error'), { description: summary })
    }
  } catch (e) {
    toast.error(t('settings.resync_error'), { description: String(e) })
  }
}

const latestLabel = computed(() => {
  const u = update.value
  if (!u) return ''
  if (u.error || !u.latest) return t('settings.update_check_unavailable')
  return u.latest
})
</script>

<template>
  <Card class="p-6 space-y-4">
    <h2 class="text-lg font-semibold">{{ t('settings.section.about') }}</h2>
    <dl class="text-sm grid grid-cols-[10rem_1fr] gap-y-2">
      <dt class="text-muted-foreground">{{ t('settings.version') }}</dt>
      <dd>v{{ APP_VERSION }}</dd>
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

    <div class="space-y-2">
      <div class="flex items-center gap-3">
        <h3 class="text-sm font-medium">{{ t('settings.resync_section') }}</h3>
        <Button size="sm" variant="outline" :disabled="resyncing" @click="resyncLibrary">
          <FolderSync class="h-3.5 w-3.5" :class="resyncing ? 'animate-spin' : ''" />
          <span class="ml-1.5">{{ resyncing ? t('settings.resync_running') : t('settings.resync') }}</span>
        </Button>
      </div>
      <p class="text-xs text-muted-foreground">{{ t('settings.resync_help') }}</p>
    </div>

    <hr class="border-border" />

    <VerifyLibrary />

    <hr class="border-border" />

    <DesktopOnly>
    <NeedsNetwork>
    <div class="space-y-3">
      <div class="flex items-center gap-3">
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

        <div v-if="update.has_update" class="flex items-center gap-3 rounded-md bg-accent/50 p-3">
          <Download class="h-4 w-4 text-primary shrink-0" />
          <div class="flex-1 text-sm">
            <p>{{ t('settings.update_available', { latest: update.latest }) }}</p>
            <p v-if="!update.can_install && update.install_note && !update.managed_by"
               class="text-xs text-muted-foreground mt-1">
              {{ update.install_note }}
            </p>
          </div>
          <Button
            v-if="update.can_install"
            size="sm"
            :disabled="installing"
            @click="confirmOpen = true"
          >
            {{ installing ? t('settings.update_installing') : t('settings.update_install') }}
          </Button>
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
    </div>
    </NeedsNetwork>
    </DesktopOnly>
  </Card>
</template>
