<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useEventListener } from '@vueuse/core'
import { hasModifier, isTypingTarget } from '@/lib/keys'
import { cn, dialogClass } from '@/lib/utils'
import Button from '@/components/ui/Button.vue'

const { t } = useI18n()
const dialog = ref<HTMLDialogElement | null>(null)
// Macs show ⌘; Ctrl works there too, but ⌘ is what people reach for.
const mod = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘' : 'Ctrl'

const rows = computed(() => [
  { keys: 'j / k', label: t('shortcuts.nav') },
  { keys: 'Enter', label: t('shortcuts.open') },
  { keys: 's', label: t('shortcuts.star') },
  { keys: 'x', label: t('shortcuts.select') },
  { keys: 'Shift + x', label: t('shortcuts.select_range') },
  { keys: '/', label: t('shortcuts.search') },
  { keys: '← / →', label: t('shortcuts.prev_next') },
  { keys: 'u / Esc', label: t('shortcuts.back_to_library') },
  { keys: 'Esc', label: t('shortcuts.escape') },
  { keys: `${mod} + Z`, label: t('shortcuts.undo') },
  { keys: `${mod} + Shift + Z`, label: t('shortcuts.redo') },
  { keys: '?', label: t('shortcuts.help') },
])

function onKeydown(e: KeyboardEvent) {
  if (e.key !== '?' || isTypingTarget(e) || hasModifier(e)) return
  e.preventDefault()
  dialog.value?.showModal()
}

useEventListener(window, 'keydown', onKeydown)
</script>

<template>
  <dialog
    ref="dialog"
    aria-labelledby="shortcuts-title"
    :class="cn(dialogClass, 'max-w-sm')"
  >
    <div class="space-y-3 p-5">
      <h2 id="shortcuts-title" class="font-semibold">{{ t('shortcuts.title') }}</h2>
      <dl class="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-2 text-sm">
        <template v-for="r in rows" :key="r.keys">
          <dt>
            <kbd class="rounded-sm border border-hairline bg-accent px-1.5 py-0.5 font-mono text-xs">{{ r.keys }}</kbd>
          </dt>
          <dd class="text-muted-foreground">{{ r.label }}</dd>
        </template>
      </dl>
      <div class="flex justify-end">
        <Button variant="ghost" size="sm" @click="dialog?.close()">
          {{ t('shortcuts.close') }}
        </Button>
      </div>
    </div>
  </dialog>
</template>
