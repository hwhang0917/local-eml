<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { fieldClass } from '@/lib/utils'
import type { S3ImportConfig } from '@/lib/api'
import { useS3Form } from '@/composables/useS3Form'
import { awsRegions } from '@/lib/s3Region'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import PromptDialog from '@/components/ui/PromptDialog.vue'
import S3ProfileCard from '@/components/S3ProfileCard.vue'
import NewProfileCard from '@/components/NewProfileCard.vue'

// i18n keys rather than strings, so the page stays the only place that knows
// which namespace it speaks.
const props = defineProps<{
  titleKey: string
  hintKey?: string
  confirmTitleKey: string
  confirmHintKey: string
  startKey: string
  // The button that opens the confirm step, and the line under the buttons
  // that says what saving the connection is for.
  nextKey: string
  saveHintKey: string
  busyKey: string
  busy: boolean
  start: (cfg: S3ImportConfig) => Promise<void>
}>()

const { t } = useI18n()
const {
  s3, confirming, valid, credsLabel, usesEndpoint, regionCheck,
  profiles, selectedProfileId, activeProfile, deleteConfirmOpen,
  selectProfile, saveProfile, saveProfileAs, deleteProfile, review, cancel, confirm: confirmS3,
  nameDialogOpen, saving, suggestedName,
} = useS3Form()

</script>

<template>
  <Card v-if="confirming" class="p-6">
    <div class="flex items-start justify-between gap-4 mb-4">
      <div>
        <h3 class="text-lg font-semibold mb-1">{{ t(confirmTitleKey) }}</h3>
        <p class="text-sm text-muted-foreground">{{ t(confirmHintKey) }}</p>
      </div>
      <div class="flex gap-2 shrink-0">
        <Button variant="outline" @click="cancel">{{ t('import.cancel') }}</Button>
        <Button :disabled="busy" @click="confirmS3(props.start)">{{ busy ? t(busyKey) : t(startKey) }}</Button>
      </div>
    </div>
    <dl class="text-sm space-y-2">
      <div class="flex gap-3">
        <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.s3_bucket') }}</dt>
        <dd class="font-mono">{{ s3.bucket }}</dd>
      </div>
      <div class="flex gap-3">
        <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.s3_prefix') }}</dt>
        <dd class="font-mono">{{ s3.prefix || '—' }}</dd>
      </div>
      <div class="flex gap-3">
        <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.s3_endpoint') }}</dt>
        <dd class="font-mono break-all">
          {{ usesEndpoint ? s3.endpoint : t('import.s3_endpoint_aws') }}
          <span v-if="usesEndpoint && s3.pathStyle" class="font-sans text-muted-foreground">
            · {{ t('import.s3_path_style') }}
          </span>
        </dd>
      </div>
      <div class="flex gap-3">
        <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.s3_region') }}</dt>
        <dd class="font-mono">
          {{ s3.region || (usesEndpoint ? 'us-east-1' : t('import.s3_region_default')) }}
        </dd>
      </div>
      <div class="flex gap-3">
        <dt class="w-28 text-muted-foreground shrink-0">{{ t('import.s3_creds') }}</dt>
        <dd>{{ credsLabel }}</dd>
      </div>
    </dl>
  </Card>

  <Card v-else class="p-6 space-y-4">
    <div>
      <h3 class="text-lg font-semibold mb-1">{{ t(titleKey) }}</h3>
      <p v-if="hintKey" class="text-sm text-muted-foreground">{{ t(hintKey) }}</p>
    </div>

    <section class="space-y-2" :aria-label="t('import.s3_profiles_title')">
      <div class="flex items-baseline justify-between gap-3">
        <h4 class="text-sm font-medium">{{ t('import.s3_profiles_title') }}</h4>
        <span v-if="profiles.length" class="text-xs text-muted-foreground">
          {{ t('import.s3_profiles_count', { n: profiles.length }, profiles.length) }}
        </span>
      </div>
      <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        <S3ProfileCard
          v-for="p in profiles"
          :key="p.id"
          :profile="p"
          :selected="p.id === selectedProfileId"
          @select="selectProfile(p)"
        />
        <NewProfileCard
          :selected="selectedProfileId == null"
          :label="t('import.s3_profile_new_card')"
          @select="selectProfile(null)"
        />
      </div>
    </section>

    <p class="text-sm text-muted-foreground">{{ t('import.s3_creds_optional') }}</p>
    <div class="grid gap-4 sm:grid-cols-2">
      <label class="space-y-1">
        <span class="text-sm">{{ t('import.s3_access_key') }}</span>
        <input v-model="s3.accessKeyId" :class="fieldClass" autocomplete="off" />
      </label>
      <label class="space-y-1">
        <span class="text-sm">{{ t('import.s3_secret_key') }}</span>
        <input v-model="s3.secretAccessKey" type="password" :class="fieldClass" autocomplete="off" />
      </label>
      <label class="space-y-1">
        <span class="text-sm">{{ t('import.s3_session_token') }}</span>
        <input v-model="s3.sessionToken" type="password" :class="fieldClass" autocomplete="off" />
      </label>
      <label class="space-y-1">
        <span class="text-sm">{{ t('import.s3_region') }}</span>
        <input
          v-model="s3.region"
          :class="fieldClass"
          list="aws-regions"
          placeholder="us-east-1"
          :aria-invalid="regionCheck.status === 'invalid' || undefined"
          :aria-describedby="regionCheck.status !== 'ok' ? 's3-region-hint' : undefined"
          autocomplete="off"
        />
        <datalist id="aws-regions">
          <option v-for="r in awsRegions" :key="r.code" :value="r.code">{{ r.name }}</option>
        </datalist>
        <span
          v-if="regionCheck.status !== 'ok'"
          id="s3-region-hint"
          class="flex flex-wrap items-center gap-x-2 text-xs"
          :class="regionCheck.status === 'invalid' ? 'text-destructive' : 'text-muted-foreground'"
          role="status"
        >
          <span>
            {{ regionCheck.status === 'invalid'
              ? t('import.s3_region_invalid', { region: s3.region?.trim() })
              : t('import.s3_region_unknown', { region: s3.region?.trim() }) }}
          </span>
          <button
            v-if="regionCheck.suggestion"
            type="button"
            class="underline underline-offset-2 font-medium text-foreground"
            @click.prevent="s3.region = regionCheck.suggestion!"
          >
            {{ t('import.s3_region_use', { region: regionCheck.suggestion }) }}
          </button>
        </span>
      </label>
      <label class="space-y-1">
        <span class="text-sm">{{ t('import.s3_bucket') }} *</span>
        <input v-model="s3.bucket" :class="fieldClass" autocomplete="off" />
      </label>
      <label class="space-y-1">
        <span class="text-sm">{{ t('import.s3_prefix') }}</span>
        <input v-model="s3.prefix" :class="fieldClass" placeholder="mail/2026/" autocomplete="off" />
      </label>
    </div>

    <section class="space-y-3 rounded-md border p-4" :aria-label="t('import.s3_compat_title')">
      <div>
        <h4 class="text-sm font-medium">{{ t('import.s3_compat_title') }}</h4>
        <p class="text-sm text-muted-foreground">{{ t('import.s3_compat_hint') }}</p>
      </div>
      <div class="grid gap-4 sm:grid-cols-2">
        <label class="space-y-1">
          <span class="text-sm">{{ t('import.s3_endpoint') }}</span>
          <input
            v-model="s3.endpoint"
            :class="fieldClass"
            placeholder="http://localhost:9000"
            autocomplete="off"
            data-testid="s3-endpoint"
          />
        </label>
        <label class="flex items-start gap-2 sm:pt-6">
          <input v-model="s3.pathStyle" type="checkbox" class="mt-1" data-testid="s3-path-style" />
          <span class="space-y-0.5">
            <span class="block text-sm">{{ t('import.s3_path_style') }}</span>
            <span class="block text-xs text-muted-foreground">{{ t('import.s3_path_style_hint') }}</span>
          </span>
        </label>
      </div>
    </section>

    <div class="flex flex-wrap items-center gap-2">
      <Button variant="outline" :disabled="!valid" @click="saveProfile">
        {{ activeProfile ? t('import.s3_profile_save') : t('import.s3_profile_save_new') }}
      </Button>
      <PromptDialog
        v-model:open="nameDialogOpen"
        :title="t('import.s3_name_title')"
        :description="t('import.s3_name_body')"
        :label="t('import.s3_name_label')"
        :initial-value="suggestedName"
        :confirm-label="t('import.s3_profile_save_new')"
        :cancel-label="t('import.cancel')"
        :busy="saving"
        @submit="saveProfileAs"
      />
      <Button v-if="activeProfile" variant="outline" @click="deleteConfirmOpen = true">
        {{ t('import.s3_profile_delete') }}
      </Button>
      <ConfirmDialog
        v-model:open="deleteConfirmOpen"
        :title="t('import.s3_profile_delete_confirm', { name: activeProfile?.name ?? '' })"
        :description="t('import.profile_delete_body')"
        :confirm-label="t('import.s3_profile_delete')"
        :cancel-label="t('import.cancel')"
        destructive
        @confirm="deleteProfile"
      />
      <Button class="ml-auto" :disabled="!valid" data-testid="s3-next" @click="review">{{ t(nextKey) }}</Button>
    </div>
    <p v-if="!activeProfile" class="text-xs text-muted-foreground">{{ t(saveHintKey) }}</p>
  </Card>
</template>
