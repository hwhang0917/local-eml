<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { segmentClass } from '@/lib/utils'
import { useImports } from '@/composables/useImports'
import { useSession } from '@/composables/useSession'
import { api } from '@/lib/api'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import S3FormCard from '@/components/S3FormCard.vue'
import JobRunCard from '@/components/JobRunCard.vue'
import BackupSummaryCard from '@/components/BackupSummaryCard.vue'
import NeedsNetwork from '@/components/NeedsNetwork.vue'
import DesktopOnlyNote from '@/components/DesktopOnlyNote.vue'
import { desktopOnlyClass } from '@/lib/utils'
import { FETCH_DOWNLOADS, fetchDownload } from '@/lib/download'
import { toast } from 'vue-sonner'

const { t } = useI18n()
const { exportRuns, clearFinished, exportActive, startS3Export } = useImports()
const finishedExportCount = computed(() => exportRuns.value.filter((r) => r.done).length)
const { isDemo } = useSession()

type Mode = 'zip' | 's3'
const mode = ref<Mode>('zip')

const downloading = ref(false)

async function downloadZip() {
  if (!FETCH_DOWNLOADS) {
    window.location.assign(api.exportZipURL())
    return
  }
  // The web version fetches the file itself (see lib/download.ts).
  downloading.value = true
  const loading = toast.loading(t('download.preparing'))
  try {
    await fetchDownload(api.exportZipURL(), undefined, 'local-eml-export.zip')
  } catch (err) {
    toast.error(t('download.failed'), { description: String(err) })
  } finally {
    toast.dismiss(loading)
    downloading.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <div class="inline-flex max-w-full flex-wrap gap-1 p-1 rounded-lg bg-muted">
        <button :class="segmentClass(mode === 'zip')" :aria-pressed="mode === 'zip'" @click="mode = 'zip'">
          {{ t('export.mode_zip') }}
        </button>
        <button
          :class="[segmentClass(mode === 's3'), isDemo && desktopOnlyClass]"
          :aria-pressed="mode === 's3'"
          :aria-disabled="isDemo || undefined"
          :title="isDemo ? t('app.desktop_only_hint') : undefined"
          @click="!isDemo && (mode = 's3')"
        >
          {{ t('export.mode_s3') }}
        </button>
      </div>
      <DesktopOnlyNote v-if="isDemo" />
    </div>

    <Card v-if="mode === 'zip'" class="p-6 space-y-4">
      <div>
        <h2 class="text-lg font-semibold mb-1">{{ t('export.zip_title') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('export.zip_hint') }}</p>
      </div>
      <div class="flex justify-end">
        <Button :disabled="downloading" @click="downloadZip">{{ t('export.zip_download') }}</Button>
      </div>
    </Card>

    <NeedsNetwork v-else>
      <S3FormCard
        title-key="export.s3_title"
        hint-key="export.s3_hint"
        confirm-title-key="export.confirm_title"
        confirm-hint-key="export.s3_confirm_hint"
        start-key="export.start"
        next-key="export.s3_next"
        save-hint-key="export.s3_save_hint"
        busy-key="export.busy"
        :busy="exportActive"
        :start="startS3Export"
      />
    </NeedsNetwork>

    <div v-if="finishedExportCount > 1" class="flex justify-end">
      <Button size="sm" variant="ghost" @click="clearFinished('export')">
        {{ t('import.clear_finished', { n: finishedExportCount }) }}
      </Button>
    </div>
    <JobRunCard v-for="run in exportRuns" :key="run.id" :run="run" label-key="export.export_label" />

    <BackupSummaryCard />
  </div>
</template>
