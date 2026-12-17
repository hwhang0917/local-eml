<script setup lang="ts">
import { computed, ref, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { Check, Pipette, Plus, Trash2, TriangleAlert } from '@lucide/vue'
import { api, ApiError, type Category } from '@/lib/api'
import { useCategories } from '@/composables/useCategories'
import { SUGGESTED_COLORS, SUGGESTION_COUNT, confusableWith, displayColor, isCustomColor, orderSuggestions } from '@/lib/categories'
import { cn } from '@/lib/utils'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import CategoryDot from '@/components/ui/CategoryDot.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'

const { t } = useI18n()
const { categories, labelFor, reload } = useCategories()

const busy = ref(false)


// Clearing the field is meaningful for a built-in colour: it restores the
// colour's own name. A custom colour has no such name to fall back on, so an
// emptied field just puts the old name back.
async function rename(c: Category, input: HTMLInputElement) {
  const name = input.value.trim()
  if (name === c.name) return
  if (!name && isCustomColor(c.color)) {
    input.value = c.name
    return
  }
  busy.value = true
  try {
    const saved = await api.renameCategory(c.id, name)
    const i = categories.value.findIndex((x) => x.id === c.id)
    if (i >= 0) categories.value[i] = saved
  } catch (e) {
    await reload() // drop the optimistic edit
    toast.error(t('settings.category_save_error'), { description: String(e) })
  } finally {
    busy.value = false
  }
}

// --- New category ---------------------------------------------------------

const usedColors = computed(() => new Set(categories.value.map((c) => c.color.toLowerCase())))
// Ten hues nobody has taken yet, so the row never offers a colour that would
// be refused, and ordered so the first ones stay apart from the categories
// already there for colour-blind eyes as well.
const suggestions = computed(() =>
  orderSuggestions(
    SUGGESTED_COLORS.filter((s) => !usedColors.value.has(s.hex)),
    categories.value.map((c) => c.color),
  ).slice(0, SUGGESTION_COUNT),
)

const newName = ref('')
const newColor = ref<string>('')
// The native picker's last value, kept apart so picking a suggestion and then
// coming back to "custom" restores what the user had mixed.
const customColor = ref('#3b82f6')
const customPicked = computed(
  () => !!newColor.value && !suggestions.value.some((s) => s.hex === newColor.value),
)
const colorTaken = computed(() => !!newColor.value && usedColors.value.has(newColor.value.toLowerCase()))
// A soft warning, not a block: the colour is allowed, but it would sit next to
// one that looks the same to someone (or to everyone).
const lookalike = computed(() => {
  if (!isCustomColor(newColor.value) || colorTaken.value) return null
  const hit = confusableWith(newColor.value, categories.value)
  if (!hit) return null
  const name = labelFor(hit.category)
  if (hit.vision === 'normal') return t('settings.category_color_close', { name })
  return t(hit.vision === 'tritan' ? 'settings.category_color_close_by' : 'settings.category_color_close_rg', { name })
})
const canCreate = computed(
  () => !busy.value && newName.value.trim() !== '' && isCustomColor(newColor.value) && !colorTaken.value,
)

function pickSuggestion(hex: string) {
  newColor.value = hex
}
function pickCustom(e: Event) {
  customColor.value = (e.target as HTMLInputElement).value.toLowerCase()
  newColor.value = customColor.value
}

// Start on the first free suggestion, so the common case is: type a name, press Add.
function resetForm() {
  newName.value = ''
  newColor.value = suggestions.value[0]?.hex ?? customColor.value
}
onMounted(async () => {
  await reload()
  resetForm()
})

async function create() {
  if (!canCreate.value) return
  busy.value = true
  try {
    const saved = await api.createCategory(newName.value.trim(), newColor.value)
    categories.value = [...categories.value, saved]
    toast.success(t('settings.category_created', { name: saved.name }))
    resetForm()
  } catch (e) {
    const key = e instanceof ApiError && e.status === 409 ? 'settings.category_create_conflict' : 'settings.category_save_error'
    toast.error(t(key), { description: String(e) })
    await reload()
  } finally {
    busy.value = false
  }
}

// --- Delete ---------------------------------------------------------------

const pendingDelete = ref<Category | null>(null)
const deleteOpen = computed({
  get: () => pendingDelete.value !== null,
  set: (v) => { if (!v) pendingDelete.value = null },
})

async function confirmDelete() {
  const c = pendingDelete.value
  if (!c) return
  busy.value = true
  try {
    const r = await api.deleteCategory(c.id)
    categories.value = categories.value.filter((x) => x.id !== c.id)
    toast.success(t('settings.category_deleted', { name: labelFor(c), count: r.affected }, r.affected))
  } catch (e) {
    toast.error(t('settings.category_delete_error'), { description: String(e) })
    await reload()
  } finally {
    busy.value = false
  }
}

const swatch = 'relative h-7 w-7 shrink-0 rounded-full outline-none ring-offset-2 ring-offset-background '
  + 'focus-visible:ring-2 focus-visible:ring-ring'
</script>

<template>
  <div class="space-y-6">
  <Card class="p-4 sm:p-6 space-y-4">
    <h2 class="text-lg font-semibold">{{ t('settings.section.categories') }}</h2>
    <p class="text-sm text-muted-foreground">{{ t('settings.categories_help') }}</p>

    <ul class="text-sm divide-y" data-testid="category-list">
      <li v-for="c in categories" :key="c.id" class="py-2 flex items-center gap-3">
        <CategoryDot :color="c.color" :name="labelFor(c)" size="md" />
        <input
          :value="c.name"
          :placeholder="labelFor(c)"
          :aria-label="t('settings.category_name')"
          :disabled="busy"
          maxlength="64"
          class="flex-1 min-w-0 rounded-sm border border-transparent bg-transparent px-2 py-1 text-sm
            hover:border-hairline focus:border-hairline focus:outline-none focus:ring-2 focus:ring-ring
            disabled:opacity-50"
          @keyup.enter="($event.target as HTMLInputElement).blur()"
          @blur="rename(c, $event.target as HTMLInputElement)"
        />
        <button
          v-if="isCustomColor(c.color)"
          type="button"
          class="inline-flex h-7 w-7 items-center justify-center rounded-sm text-muted-foreground
            hover:bg-accent hover:text-destructive focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring
            disabled:opacity-50"
          :title="t('settings.category_delete')"
          :aria-label="t('settings.category_delete_named', { name: labelFor(c) })"
          :disabled="busy"
          @click="pendingDelete = c"
        >
          <Trash2 class="h-4 w-4" />
        </button>
        <!-- Keeps the name fields of built-in rows the same width as custom ones. -->
        <span v-else class="w-7 shrink-0" aria-hidden="true" />
      </li>
    </ul>
  </Card>

  <Card class="p-4 sm:p-6 space-y-4" data-testid="new-category">
    <div class="space-y-1">
      <h3 class="text-base font-semibold">{{ t('settings.category_new_title') }}</h3>
      <p class="text-sm text-muted-foreground">{{ t('settings.category_new_help') }}</p>
    </div>

    <form class="space-y-4" @submit.prevent="create">
      <label class="block space-y-1.5">
        <span class="text-sm font-medium">{{ t('settings.category_name') }}</span>
        <div class="flex items-center gap-3">
          <CategoryDot :color="newColor || undefined" :name="newName.trim() || undefined" size="md" />
          <input
            v-model="newName"
            :placeholder="t('settings.category_name_placeholder')"
            maxlength="64"
            data-testid="new-category-name"
            class="h-9 flex-1 min-w-0 rounded-sm border border-hairline bg-background px-3 text-sm
              placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-ring"
          />
        </div>
      </label>

      <fieldset class="space-y-2">
        <legend class="text-sm font-medium">{{ t('settings.category_color') }}</legend>
        <div class="flex flex-wrap items-center gap-2" role="radiogroup" :aria-label="t('settings.category_color')">
          <button
            v-for="s in suggestions"
            :key="s.hex"
            type="button"
            role="radio"
            :aria-checked="newColor === s.hex"
            :aria-label="t(`settings.color.${s.key}`)"
            :title="t(`settings.color.${s.key}`)"
            :class="cn(swatch, newColor === s.hex && 'ring-2 ring-foreground/70')"
            :style="{ backgroundColor: displayColor(s.hex) }"
            @click="pickSuggestion(s.hex)"
          >
            <Check v-if="newColor === s.hex" class="absolute inset-0 m-auto h-4 w-4 text-white drop-shadow" />
          </button>

          <span class="mx-1 h-6 w-px bg-hairline" aria-hidden="true" />

          <!-- The native picker sits invisibly over the swatch: one click opens
               the OS colour dialog, and the swatch shows what it returned. -->
          <label
            :class="cn(swatch, 'cursor-pointer overflow-hidden border border-dashed border-muted-foreground/60',
              customPicked && 'border-solid border-transparent ring-2 ring-foreground/70')"
            :style="customPicked ? { backgroundColor: displayColor(newColor) } : undefined"
            :title="t('settings.category_custom_color')"
          >
            <Pipette
              :class="cn('absolute inset-0 m-auto h-3.5 w-3.5', customPicked ? 'text-white drop-shadow' : 'text-muted-foreground')"
            />
            <input
              type="color"
              :value="customColor"
              :aria-label="t('settings.category_custom_color')"
              class="absolute inset-0 h-full w-full cursor-pointer opacity-0"
              data-testid="custom-color"
              @input="pickCustom"
            />
          </label>
          <span class="text-xs text-muted-foreground tabular-nums">
            {{ customPicked ? newColor : t('settings.category_custom_color') }}
          </span>
        </div>
        <p v-if="colorTaken" class="text-xs text-destructive">{{ t('settings.category_color_taken') }}</p>
        <p v-else-if="lookalike" class="flex items-center gap-1.5 text-xs text-amber-700 dark:text-amber-400" data-testid="color-lookalike">
          <TriangleAlert class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />{{ lookalike }}
        </p>
      </fieldset>

      <Button type="submit" :disabled="!canCreate" data-testid="create-category">
        <Plus class="h-4 w-4" />
        {{ t('settings.category_add') }}
      </Button>
    </form>
  </Card>

  <ConfirmDialog
    v-model:open="deleteOpen"
    :title="t('settings.category_delete_title', { name: pendingDelete ? labelFor(pendingDelete) : '' })"
    :description="t('settings.category_delete_body')"
    :confirm-label="t('settings.category_delete')"
    :cancel-label="t('settings.category_delete_cancel')"
    destructive
    @confirm="confirmDelete"
  />
  </div>
</template>
