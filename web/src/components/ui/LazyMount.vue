<script setup lang="ts">
import { nextTick, ref } from 'vue'

// Shows the idle slot until the pointer or keyboard focus reaches it, then
// swaps in the default slot. For widgets repeated on every list row (tooltips,
// menus) whose setup cost would otherwise all land on the first paint. The
// idle slot should look like the widget's trigger; when focus arrived by
// keyboard it moves on to the trigger the widget renders in its place.
const props = defineProps<{
  /** Mount the default slot right away, for callers that only sometimes defer. */
  eager?: boolean
}>()
const armed = ref(props.eager)
const root = ref<HTMLElement | null>(null)
function arm(ev: Event) {
  if (armed.value) return
  armed.value = true
  if (ev.type === 'focusin') {
    void nextTick(() => root.value?.querySelector<HTMLElement>('button, a[href], [tabindex]:not([tabindex="-1"])')?.focus())
  }
}
</script>

<template>
  <span ref="root" class="contents" @pointerover="arm" @focusin="arm">
    <slot v-if="armed" />
    <slot v-else name="idle" />
  </span>
</template>
