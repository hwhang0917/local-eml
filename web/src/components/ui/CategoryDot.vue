<script setup lang="ts">
import { computed } from 'vue'
import { displayColor } from '@/lib/categories'
import { colorVision, inkFor } from '@/lib/colorVision'

const props = defineProps<{ color?: string; name?: string; size?: 'sm' | 'md' }>()

// With a colour vision setting on, a named dot grows a little and carries the
// first letter of its name, so two categories that look alike still differ:
// the second cue, like the position of a traffic light.
const letter = computed(() => {
  if (colorVision.value === 'default' || !props.color || !props.name) return ''
  return (Array.from(props.name.trim())[0] ?? '').toLocaleUpperCase()
})

const fill = computed(() => displayColor(props.color))

// No colour means "uncategorized": a hollow ring rather than a filled dot, so an
// unassigned row reads as empty instead of as a grey category.
// Without a name the dot sits next to text or inside a labelled button, so it
// is decoration: hidden from screen readers rather than an unnamed image.
const cls = computed(() => [
  'inline-block shrink-0 rounded-full',
  letter.value
    ? [
        'inline-flex items-center justify-center font-semibold leading-none',
        props.size === 'md' ? 'h-4 w-4 text-[0.625rem]' : 'h-3.5 w-3.5 text-[0.5625rem]',
      ]
    : props.size === 'md' ? 'h-3 w-3' : 'h-2.5 w-2.5',
  props.color ? '' : 'border border-dashed border-muted-foreground/60',
])

const style = computed(() =>
  props.color ? { backgroundColor: fill.value, color: letter.value ? inkFor(fill.value) : undefined } : undefined,
)
</script>

<template>
  <span v-if="name" :class="cls" :style="style" role="img" :aria-label="name" :title="name" data-testid="category-dot"><span
    v-if="letter"
    aria-hidden="true"
  >{{ letter }}</span></span>
  <span v-else :class="cls" :style="style" aria-hidden="true" data-testid="category-dot" />
</template>
