<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { Plus, X } from '@lucide/vue'
import { api, type MyAddresses } from '@/lib/api'
import { contactRoute } from '@/lib/contacts'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'

// The user's own addresses. They are hidden from Contacts, and from:me,
// to:me and with:me search for them. Until the user saves a list here the
// app guesses, and says so.

const { t, locale } = useI18n()
const n = (v: number) => v.toLocaleString(locale.value)
const info = ref<MyAddresses | null>(null)
const busy = ref(false)
const input = ref('')

async function load() {
  try {
    info.value = await api.getMyAddresses()
  } catch (e) {
    toast.error(t('my_addresses.load_error'), { description: String(e) })
  }
}
onMounted(load)

const ADDRESS = /^[^\s@<>",;]+@[^\s@<>",;]+\.[^\s@<>",;]+$/
const typed = computed(() => input.value.trim().toLowerCase())
const canAdd = computed(() => ADDRESS.test(typed.value) && !info.value?.addresses.includes(typed.value))

async function save(addresses: string[], done: string) {
  busy.value = true
  try {
    await api.setMyAddresses(addresses)
    await load()
    toast.success(done)
  } catch (e) {
    toast.error(t('my_addresses.save_error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}
function add(address: string) {
  if (!info.value) return
  void save([...info.value.addresses, address], t('my_addresses.added', { address }))
  input.value = ''
}
function remove(address: string) {
  if (!info.value) return
  void save(info.value.addresses.filter((a) => a !== address), t('my_addresses.removed', { address }))
}
function confirmGuess() {
  if (info.value) void save(info.value.addresses, t('my_addresses.confirmed'))
}
</script>

<template>
  <div class="space-y-6">
    <Card class="p-4 sm:p-6 space-y-4">
      <h2 class="text-lg font-semibold">{{ t('my_addresses.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('my_addresses.help') }}</p>

      <div
        v-if="info?.guessed"
        class="flex flex-wrap items-center gap-3 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm"
        data-testid="my-addresses-guessed"
      >
        <span class="flex-1">{{ info.addresses.length ? t('my_addresses.guessed') : t('my_addresses.none_guessed') }}</span>
        <Button v-if="info.addresses.length" size="sm" variant="outline" :disabled="busy" @click="confirmGuess">
          {{ t('my_addresses.confirm') }}
        </Button>
      </div>

      <ul v-if="info?.addresses.length" class="divide-y divide-hairline rounded-md border border-hairline text-sm">
        <li v-for="a in info.addresses" :key="a" class="flex items-center gap-3 px-3 py-2">
          <RouterLink :to="contactRoute(a)" class="min-w-0 flex-1 truncate hover:underline">{{ a }}</RouterLink>
          <button
            type="button"
            :aria-label="t('my_addresses.remove_named', { address: a })"
            :title="t('my_addresses.remove')"
            class="inline-flex h-7 w-7 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-foreground"
            :disabled="busy"
            @click="remove(a)"
          >
            <X class="h-4 w-4" />
          </button>
        </li>
      </ul>
      <p v-else-if="info && !info.guessed" class="text-sm text-muted-foreground">{{ t('my_addresses.empty') }}</p>

      <form class="flex flex-wrap items-center gap-2" @submit.prevent="canAdd && add(typed)">
        <Input
          v-model="input"
          type="email"
          class="w-full max-w-80"
          :placeholder="t('my_addresses.placeholder')"
          :aria-label="t('my_addresses.placeholder')"
          data-testid="my-addresses-input"
        />
        <Button type="submit" size="sm" :disabled="!canAdd || busy">
          <Plus class="h-4 w-4" />
          <span class="ml-1">{{ t('my_addresses.add') }}</span>
        </Button>
      </form>
    </Card>

    <Card v-if="info?.suggestions.length" class="p-6 space-y-3">
      <h3 class="font-semibold">{{ t('my_addresses.suggestions_title') }}</h3>
      <p class="text-sm text-muted-foreground">{{ t('my_addresses.suggestions_help') }}</p>
      <ul class="divide-y divide-hairline text-sm">
        <li v-for="c in info.suggestions" :key="c.address" class="flex items-center gap-3 py-2">
          <span class="grid min-w-0 flex-1">
            <span class="truncate">{{ c.name ? `${c.name} <${c.address}>` : c.address }}</span>
            <span v-if="c.count" class="text-xs text-muted-foreground tabular-nums">
              {{ t('my_addresses.suggestion_counts', { to: n(c.to_count), from: n(c.from_count) }) }}
            </span>
          </span>
          <Button size="sm" variant="outline" :disabled="busy" @click="add(c.address)">{{ t('my_addresses.add') }}</Button>
        </li>
      </ul>
    </Card>

    <Card class="p-4 sm:p-6 space-y-2">
      <h3 class="font-semibold">{{ t('my_addresses.uses_title') }}</h3>
      <ul class="list-disc space-y-1 pl-5 text-sm text-muted-foreground">
        <li>{{ t('my_addresses.use_contacts') }}</li>
        <li>
          {{ t('my_addresses.use_search') }}
          <code class="rounded bg-muted px-1">from:me</code>
          <code class="rounded bg-muted px-1">to:me</code>
          <code class="rounded bg-muted px-1">with:me</code>
        </li>
        <li>{{ t('my_addresses.use_written') }}</li>
      </ul>
    </Card>
  </div>
</template>
