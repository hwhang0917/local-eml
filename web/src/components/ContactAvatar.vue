<script setup lang="ts">
import { computed } from 'vue'
import { contactHue, initials } from '@/lib/contacts'

// A round initial badge in a colour fixed by the address, so a person looks
// the same on every page. Decorative: the name beside it carries the meaning.

const props = withDefaults(defineProps<{ name: string; address: string; size?: 'sm' | 'lg' }>(), { size: 'sm' })
const letters = computed(() => initials(props.name, props.address))
const style = computed(() => ({ '--hue': String(contactHue(props.address)) }))
</script>

<template>
  <span
    aria-hidden="true"
    :style="style"
    :class="['inline-flex shrink-0 select-none items-center justify-center rounded-full font-semibold',
      'bg-[hsl(var(--hue)_70%_92%)] text-[hsl(var(--hue)_55%_32%)]',
      'dark:bg-[hsl(var(--hue)_35%_24%)] dark:text-[hsl(var(--hue)_70%_82%)]',
      size === 'lg' ? 'h-14 w-14 text-xl' : 'h-8 w-8 text-xs']"
  >{{ letters }}</span>
</template>
