<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useEventListener } from '@vueuse/core'
import { ignoreShortcut, shortcutsHelpOpen, singleKeyShortcuts } from '@/lib/keys'
import { mailLayout } from '@/lib/mailLayout'
import { cn, dialogClass } from '@/lib/utils'
import Button from '@/components/ui/Button.vue'

const { t } = useI18n()
const dialog = ref<HTMLDialogElement | null>(null)
// Macs show ⌘; Ctrl works there too, but ⌘ is what people reach for.
const mod = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘' : 'Ctrl'

// With single-key shortcuts off only the keys that still work are listed.
const rows = computed(() => singleKeyShortcuts.value ? allRows.value : [
  ...(mailLayout.value === 'folders' ? [{ keys: '↑ / ↓', label: t('shortcuts.nav') }] : []),
  { keys: 'Enter', label: t('shortcuts.open') },
  { keys: '← / →', label: t('shortcuts.prev_next') },
  { keys: 'Esc', label: t('shortcuts.back_to_library') },
  ...commonRows.value,
])
const allRows = computed(() => [
  { keys: 'j / k', label: t('shortcuts.nav') },
  { keys: 'Enter', label: t('shortcuts.open') },
  { keys: 's', label: t('shortcuts.star') },
  { keys: 'x', label: t('shortcuts.select') },
  { keys: 'Shift + x', label: t('shortcuts.select_range') },
  { keys: '/', label: t('shortcuts.search') },
  { keys: '← / →', label: t('shortcuts.prev_next') },
  { keys: 'u / Esc', label: t('shortcuts.back_to_library') },
  ...commonRows.value,
  { keys: '?', label: t('shortcuts.help') },
])
const commonRows = computed(() => [
  { keys: 'Esc', label: t('shortcuts.escape') },
  { keys: `${mod} + Z`, label: t('shortcuts.undo') },
  { keys: `${mod} + Shift + Z`, label: t('shortcuts.redo') },
])

function onKeydown(e: KeyboardEvent) {
  if (e.key !== '?' || ignoreShortcut(e)) return
  e.preventDefault()
  shortcutsHelpOpen.value = true
}

watch(shortcutsHelpOpen, (open) => {
  if (open) dialog.value?.showModal()
})

useEventListener(window, 'keydown', onKeydown)
</script>

<template>
  <dialog
    ref="dialog"
    aria-labelledby="shortcuts-title"
    :class="cn(dialogClass, 'max-w-sm')"
    data-testid="shortcuts-help"
    @close="shortcutsHelpOpen = false"
  >
    <div class="space-y-3 p-5">
      <h2 id="shortcuts-title" class="font-semibold">{{ t('shortcuts.title') }}</h2>
      <dl class="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-2 text-sm">
        <template v-for="r in rows" :key="r.keys + r.label">
          <dt>
            <kbd class="rounded-sm border border-hairline bg-accent px-1.5 py-0.5 font-mono text-xs">{{ r.keys }}</kbd>
          </dt>
          <dd class="text-muted-foreground">{{ r.label }}</dd>
        </template>
      </dl>
      <p v-if="!singleKeyShortcuts" class="text-xs text-muted-foreground">{{ t('shortcuts.single_key_off') }}</p>
      <div class="flex justify-end">
        <Button variant="ghost" size="sm" @click="dialog?.close()">
          {{ t('shortcuts.close') }}
        </Button>
      </div>
    </div>
  </dialog>
</template>
