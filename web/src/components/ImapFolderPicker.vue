<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { fieldClass } from '@/lib/utils'
import type { IMAPFolder } from '@/lib/api'
import Button from '@/components/ui/Button.vue'

/**
 * The IMAP form's folder field. It starts as a text box (folder names,
 * comma-separated; empty means INBOX). Scan asks the server for its folders
 * and turns it into a checkbox list with a "check all" box; "Type names"
 * goes back to the text box.
 */
const props = defineProps<{
  /** The server's folders; null shows the text box. */
  folders: IMAPFolder[] | null
  /** Names the server didn't list that the profile still asks for. */
  missing: string[]
  canScan: boolean
  scanning: boolean
  /** Shown under the field, e.g. how background sync treats the folders. */
  note?: string
  /** Why Scan is greyed out; defaults to the server/username/password text. */
  scanNeeds?: string
}>()
const text = defineModel<string>('text', { required: true })
const selected = defineModel<string[]>('selected', { required: true })
const emit = defineEmits<{ scan: []; 'use-text': [] }>()

const { t } = useI18n()

const allChecked = computed(
  () => !!props.folders?.length && props.folders.every((f) => selected.value.includes(f.name)),
)
const someChecked = computed(() => selected.value.length > 0 && !allChecked.value)

function toggleAll(on: boolean) {
  selected.value = on ? (props.folders ?? []).map((f) => f.name) : []
}

function toggle(name: string, on: boolean) {
  const set = new Set(selected.value)
  if (on) set.add(name)
  else set.delete(name)
  // Keep the server's order, so the import and the summary read the same.
  selected.value = (props.folders ?? []).map((f) => f.name).filter((n) => set.has(n))
}

// RFC 6154 roles the server marks; shown as a tag so Trash, Spam and
// Gmail's All Mail (a copy of everything) are easy to spot before ticking.
function specialLabel(f: IMAPFolder): string {
  return f.special ? t(`import.imap_folder_special.${f.special}`) : ''
}
</script>

<template>
  <div class="space-y-1 sm:col-span-2" data-testid="imap-folder-picker">
    <div class="flex items-center justify-between gap-2">
      <span id="imap-folder-label" class="text-sm">{{ t('import.imap_folders') }}</span>
      <button
        v-if="folders"
        type="button"
        class="text-xs text-muted-foreground underline underline-offset-2 hover:text-foreground"
        @click="emit('use-text')"
      >
        {{ t('import.imap_folders_type') }}
      </button>
    </div>

    <template v-if="!folders">
      <div class="flex gap-2">
        <input
          v-model="text"
          :class="fieldClass"
          placeholder="INBOX"
          autocomplete="off"
          aria-labelledby="imap-folder-label"
          data-testid="imap-folder-text"
        />
        <Button
          variant="outline"
          class="shrink-0"
          :disabled="!canScan || scanning"
          :title="canScan ? undefined : (scanNeeds ?? t('import.imap_folders_scan_needs'))"
          data-testid="imap-folder-scan"
          @click="emit('scan')"
        >
          {{ scanning ? t('import.imap_folders_scanning') : t('import.imap_folders_scan') }}
        </Button>
      </div>
      <p class="text-xs text-muted-foreground">{{ t('import.imap_folders_text_hint') }}</p>
      <p v-if="note" class="text-xs text-muted-foreground" data-testid="imap-folder-sync-note">{{ note }}</p>
    </template>

    <template v-else>
      <div class="rounded-md border border-border" role="group" aria-labelledby="imap-folder-label">
        <div class="flex items-center justify-between gap-2 border-b border-border px-3 py-2">
          <label class="flex items-center gap-2 text-sm font-medium">
            <input
              type="checkbox"
              :checked="allChecked"
              :indeterminate="someChecked"
              data-testid="imap-folder-all"
              @change="toggleAll(($event.target as HTMLInputElement).checked)"
            />
            {{ t('import.imap_folders_all') }}
          </label>
          <div class="flex items-center gap-3">
            <span class="text-xs text-muted-foreground">
              {{ t('import.imap_folders_count', { n: selected.length, total: folders.length }) }}
            </span>
            <button
              type="button"
              class="text-xs text-muted-foreground underline underline-offset-2 hover:text-foreground disabled:opacity-50"
              :disabled="!canScan || scanning"
              @click="emit('scan')"
            >
              {{ scanning ? t('import.imap_folders_scanning') : t('import.imap_folders_rescan') }}
            </button>
          </div>
        </div>
        <ul class="max-h-64 overflow-y-auto px-3 py-2 grid gap-x-4 gap-y-1 sm:grid-cols-2">
          <li v-for="f in folders" :key="f.name">
            <label class="flex items-center gap-2 text-sm min-w-0" :title="f.name">
              <input
                type="checkbox"
                :checked="selected.includes(f.name)"
                data-testid="imap-folder-option"
                @change="toggle(f.name, ($event.target as HTMLInputElement).checked)"
              />
              <span class="truncate font-mono">{{ f.name }}</span>
              <span
                v-if="f.special"
                class="shrink-0 rounded bg-muted px-1.5 py-0.5 text-[11px] text-muted-foreground"
              >{{ specialLabel(f) }}</span>
            </label>
          </li>
        </ul>
      </div>
      <p v-if="note && selected.length" class="text-xs text-muted-foreground" data-testid="imap-folder-sync-note">
        {{ note }}
      </p>
      <p v-if="missing.length" class="text-xs text-amber-600" role="status">
        {{ t('import.imap_folders_missing', { names: missing.join(', ') }) }}
      </p>
      <p v-else-if="selected.length === 0" class="text-xs text-amber-600" role="status">
        {{ t('import.imap_folders_none') }}
      </p>
    </template>
  </div>
</template>
