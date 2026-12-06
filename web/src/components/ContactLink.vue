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
</script>

<template>
  <RouterLink
    v-if="address"
    :to="contactRoute(address)"
    :title="t('contacts.open_named', { name: header })"
    class="rounded-xs hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    data-testid="contact-link"
    @click.stop
  ><slot>{{ header }}</slot></RouterLink>
  <span v-else><slot>{{ header }}</slot></span>
</template>
