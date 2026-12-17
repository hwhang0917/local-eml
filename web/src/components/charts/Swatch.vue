<script setup lang="ts">
import { computed } from 'vue'
import { colorVision } from '@/lib/colorVision'
import { cssPattern, patternFor } from '@/lib/patterns'

// A legend square in a chart part's colour, and its pattern when a colour
// vision setting is on, so the legend matches the bar it explains.
const props = defineProps<{ color: string }>()

const style = computed(() => ({
  background: props.color,
  ...(colorVision.value === 'default' ? {} : cssPattern(patternFor(props.color))),
}))
</script>

<template>
  <span class="size-2.5 shrink-0 rounded-sm data-[cv]:size-3" :data-cv="colorVision === 'default' ? undefined : ''" :style="style" aria-hidden="true" />
</template>
