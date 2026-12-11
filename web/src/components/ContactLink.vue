<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { addressOf, contactRoute } from '@/lib/contacts'

// A sender or recipient as a link to their contact page. Text the server
// could not read an address from stays plain. The click stops here so a
// clickable row around it doesn't also open.

const props = defineProps<{ header: string }>()
const { t } = useI18n()
const address = computed(() => addressOf(props.header))
// Where a long address may wrap in a narrow window: after the @ and before
// each dot, rather than wherever the line happens to run out.
const pieces = computed(() => props.header.split(/(?<=@)|(?=\.)/))
</script>

<template>
  <RouterLink
    v-if="address"
    :to="contactRoute(address)"
    :title="t('contacts.open_named', { name: header })"
    class="rounded-xs hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    data-testid="contact-link"
    @click.stop
  ><slot><template v-for="(p, i) in pieces" :key="i"><wbr v-if="i" />{{ p }}</template></slot></RouterLink>
  <span v-else><slot><template v-for="(p, i) in pieces" :key="i"><wbr v-if="i" />{{ p }}</template></slot></span>
</template>
