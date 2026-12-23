<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { Monitor, Moon, Sun } from '@lucide/vue'
import { setLocale, type Locale } from '@/i18n'
import { dateFormat, weekStartsOn, type DateFormat, type WeekStart } from '@/lib/format'
import { TEXT_SIZES, textSize, type TextSize } from '@/lib/textSize'
import { MAIL_LAYOUTS, mailLayout } from '@/lib/mailLayout'
import { THEMES, theme } from '@/lib/theme'
import { FONT_FAMILY, READING_FONTS, READING_SPACINGS, loadReadingFont, readingFont, readingSpacing } from '@/lib/readingFont'
import { COLOR_VISIONS, colorVision, type ColorVision } from '@/lib/colorVision'
import { shortcutsHelpOpen, singleKeyShortcuts } from '@/lib/keys'
import { CATEGORY_COLORS } from '@/lib/categories'
import CategoryDot from '@/components/ui/CategoryDot.vue'
import Swatch from '@/components/charts/Swatch.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from '@/components/ui/select'
import { cn } from '@/lib/utils'

// General = what used to be two pages, Locale and Appearance. Everything here
// is kept in this browser's localStorage, which the note at the bottom says once.
const { t, locale } = useI18n()

const langs: { value: Locale; label: string }[] = [
  { value: 'en', label: 'English' },
  { value: 'ko', label: '한국어' },
  { value: 'ja', label: '日本語' },
  { value: 'zh-CN', label: '简体中文' },
]
const currentLangLabel = computed(
  () => langs.find((l) => l.value === locale.value)?.label ?? locale.value,
)

const dateFormats = computed<{ value: DateFormat; label: string }[]>(() => [
  { value: 'absolute', label: t('settings.date_format_absolute') },
  { value: 'relative', label: t('settings.date_format_relative') },
])
const currentDateFormatLabel = computed(
  () => dateFormats.value.find((d) => d.value === dateFormat.value)?.label ?? dateFormat.value,
)

const weekStarts = computed<{ value: WeekStart; label: string }[]>(() => [
  { value: 0, label: t('settings.week_start_sunday') },
  { value: 1, label: t('settings.week_start_monday') },
])
const currentWeekStartLabel = computed(
  () => weekStarts.value.find((w) => w.value === weekStartsOn.value)?.label ?? '',
)

const themeIcon = { system: Monitor, light: Sun, dark: Moon }

// Each font option shows its sample in its own face, so both load here.
onMounted(() => {
  void loadReadingFont('atkinson')
  void loadReadingFont('opendyslexic')
})
const fontSample = (f: string) => (f === 'default' ? undefined : { fontFamily: `'${FONT_FAMILY[f as keyof typeof FONT_FAMILY]}', sans-serif` })

// The two colours each colour vision setting is about, drawn as a split disc
// on its button. Default shows the full wheel.
const visionSwatch: Record<ColorVision, string> = {
  default: 'conic-gradient(#d81423, #ffd404, #1bd453, #5884f8, #873dfd, #d81423)',
  'red-green': 'linear-gradient(90deg, #d81423 50%, #1bd453 50%)',
  'blue-yellow': 'linear-gradient(90deg, #5884f8 50%, #ffd404 50%)',
}
const previewSeries = [1, 2, 3, 4, 5, 6].map((i) => `var(--series-${i})`)

// Each option's "Aa" is drawn at its own size relative to the current one, so
// the row reads as a scale wherever it is set.
const sample: Record<TextSize, string> = {
  xs: 'text-xs',
  sm: 'text-sm',
  md: 'text-base',
  lg: 'text-lg',
  xl: 'text-xl',
}
</script>

<template>
  <div class="space-y-6">
  <Card class="p-4 sm:p-6 space-y-5" data-testid="settings-language">
    <h2 class="text-lg font-semibold">{{ t('general.language_title') }}</h2>

    <!-- One row per choice: label and help on the left, the picker on the right. -->
    <div class="grid grid-cols-[minmax(0,1fr)] gap-x-6 gap-y-5 lg:grid-cols-[minmax(0,1fr)_auto] lg:items-center">
      <div>
        <h3 class="text-sm font-medium">{{ t('settings.language') }}</h3>
      </div>
      <Select
        :model-value="locale"
        @update:model-value="(v) => v && setLocale(v as Locale)"
      >
        <SelectTrigger class="w-full lg:w-80" :aria-label="t('settings.language')">
          <SelectValue>{{ currentLangLabel }}</SelectValue>
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="l in langs" :key="l.value" :value="l.value">
            {{ l.label }}
          </SelectItem>
        </SelectContent>
      </Select>

      <div>
        <h3 class="text-sm font-medium">{{ t('settings.date_format') }}</h3>
        <p class="text-xs text-muted-foreground">{{ t('settings.date_format_help') }}</p>
      </div>
      <Select
        :model-value="dateFormat"
        @update:model-value="(v) => v && (dateFormat = v as DateFormat)"
      >
        <SelectTrigger class="w-full lg:w-80 whitespace-nowrap" :aria-label="t('settings.date_format')">
          <SelectValue>{{ currentDateFormatLabel }}</SelectValue>
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="d in dateFormats" :key="d.value" :value="d.value">
            {{ d.label }}
          </SelectItem>
        </SelectContent>
      </Select>

      <div>
        <h3 class="text-sm font-medium">{{ t('settings.week_start') }}</h3>
        <p class="text-xs text-muted-foreground">{{ t('settings.week_start_help') }}</p>
      </div>
      <Select
        :model-value="String(weekStartsOn)"
        @update:model-value="(v) => v != null && (weekStartsOn = Number(v) as WeekStart)"
      >
        <SelectTrigger class="w-full lg:w-80" :aria-label="t('settings.week_start')">
          <SelectValue>{{ currentWeekStartLabel }}</SelectValue>
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="w in weekStarts" :key="w.value" :value="String(w.value)">
            {{ w.label }}
          </SelectItem>
        </SelectContent>
      </Select>
    </div>
  </Card>

  <Card class="p-4 sm:p-6 space-y-6">
    <h2 class="text-lg font-semibold">{{ t('settings.section.appearance') }}</h2>

    <div>
      <h3 id="theme-label" class="text-sm font-medium mb-1">{{ t('appearance.theme') }}</h3>
      <p class="text-sm text-muted-foreground mb-3">{{ t('appearance.theme_help') }}</p>
      <div role="radiogroup" aria-labelledby="theme-label" class="inline-flex flex-wrap gap-2">
        <button
          v-for="m in THEMES"
          :key="m"
          type="button"
          role="radio"
          :aria-checked="theme === m"
          :class="cn(
            'flex w-24 flex-col items-center gap-1 rounded-md border px-3 py-2',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            theme === m
              ? 'border-primary bg-primary/5 text-primary dark:bg-primary/10 dark:text-foreground'
              : 'bg-card text-foreground hover:bg-muted',
          )"
          @click="theme = m"
        >
          <component :is="themeIcon[m]" class="h-5 w-5" aria-hidden="true" />
          <span class="text-xs">{{ t(`appearance.themes.${m}`) }}</span>
        </button>
      </div>
    </div>

    <div>
      <h3 id="color-vision-label" class="text-sm font-medium mb-1">{{ t('appearance.color_vision') }}</h3>
      <p class="text-sm text-muted-foreground mb-3">{{ t('appearance.color_vision_help') }}</p>
      <div role="radiogroup" aria-labelledby="color-vision-label" class="inline-flex flex-wrap gap-2" data-testid="color-vision">
        <button
          v-for="v in COLOR_VISIONS"
          :key="v"
          type="button"
          role="radio"
          :aria-checked="colorVision === v"
          :class="cn(
            'flex min-w-24 flex-col items-center gap-1 rounded-md border px-3 py-2',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            colorVision === v
              ? 'border-primary bg-primary/5 text-primary dark:bg-primary/10 dark:text-foreground'
              : 'bg-card text-foreground hover:bg-muted',
          )"
          @click="colorVision = v"
        >
          <span class="h-5 w-5 rounded-full" :style="{ background: visionSwatch[v] }" aria-hidden="true" />
          <span class="text-xs whitespace-nowrap">{{ t(`appearance.color_visions.${v}`) }}</span>
        </button>
      </div>
      <div class="mt-4 space-y-3 rounded-md border bg-muted/50 p-4 text-sm" data-testid="color-vision-preview">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
          <span v-for="c in CATEGORY_COLORS" :key="c" class="inline-flex items-center gap-1.5">
            <CategoryDot :color="c" :name="t(`settings.color.${c}`)" size="md" />
            <span>{{ t(`settings.color.${c}`) }}</span>
          </span>
        </div>
        <div class="flex items-center gap-1.5" aria-hidden="true">
          <Swatch v-for="c in previewSeries" :key="c" :color="c" class="size-5!" />
        </div>
        <p class="text-xs text-muted-foreground">
          {{ colorVision === 'default' ? t('appearance.color_vision_preview_default') : t('appearance.color_vision_preview_on') }}
        </p>
      </div>
    </div>

    <div>
      <h3 id="text-size-label" class="text-sm font-medium mb-1">{{ t('appearance.text_size') }}</h3>
      <p class="text-sm text-muted-foreground mb-3">{{ t('appearance.text_size_help') }}</p>
      <div
        role="radiogroup"
        aria-labelledby="text-size-label"
        class="inline-flex flex-wrap gap-2"
      >
        <button
          v-for="s in TEXT_SIZES"
          :key="s"
          type="button"
          role="radio"
          :aria-checked="textSize === s"
          :class="cn(
            'flex min-w-20 flex-col items-center justify-end gap-1 rounded-md border px-3 py-2',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            textSize === s
              ? 'border-primary bg-primary/5 text-primary dark:bg-primary/10 dark:text-foreground'
              : 'bg-card text-foreground hover:bg-muted',
          )"
          @click="textSize = s"
        >
          <span :class="cn('font-semibold leading-none', sample[s])" aria-hidden="true">Aa</span>
          <span class="text-xs whitespace-nowrap">{{ t(`appearance.size.${s}`) }}</span>
        </button>
      </div>
      <p class="mt-4 rounded-md border bg-muted/50 p-4 text-sm">
        {{ t('appearance.preview') }}
      </p>
    </div>

    <div>
      <h3 id="font-label" class="text-sm font-medium mb-1">{{ t('appearance.font') }}</h3>
      <p class="text-sm text-muted-foreground mb-3">{{ t('appearance.font_help') }}</p>
      <div role="radiogroup" aria-labelledby="font-label" class="inline-flex flex-wrap gap-2" data-testid="font-options">
        <button
          v-for="f in READING_FONTS"
          :key="f"
          type="button"
          role="radio"
          :aria-checked="readingFont === f"
          :data-testid="`font-${f}`"
          :class="cn(
            'flex min-w-24 flex-col items-center justify-end gap-1 rounded-md border px-3 py-2',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            readingFont === f
              ? 'border-primary bg-primary/5 text-primary dark:bg-primary/10 dark:text-foreground'
              : 'bg-card text-foreground hover:bg-muted',
          )"
          @click="readingFont = f"
        >
          <span class="text-xl font-semibold leading-none" :style="fontSample(f)" aria-hidden="true">Aa</span>
          <span class="text-xs whitespace-nowrap">{{ t(`appearance.fonts.${f}`) }}</span>
        </button>
      </div>
    </div>

    <div>
      <h3 id="spacing-label" class="text-sm font-medium mb-1">{{ t('appearance.spacing') }}</h3>
      <p class="text-sm text-muted-foreground mb-3">{{ t('appearance.spacing_help') }}</p>
      <div role="radiogroup" aria-labelledby="spacing-label" class="inline-flex flex-wrap gap-2" data-testid="spacing-options">
        <button
          v-for="sp in READING_SPACINGS"
          :key="sp"
          type="button"
          role="radio"
          :aria-checked="readingSpacing === sp"
          :data-testid="`spacing-${sp}`"
          :class="cn(
            'flex min-w-24 flex-col items-center justify-end gap-1 rounded-md border px-3 py-2',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            readingSpacing === sp
              ? 'border-primary bg-primary/5 text-primary dark:bg-primary/10 dark:text-foreground'
              : 'bg-card text-foreground hover:bg-muted',
          )"
          @click="readingSpacing = sp"
        >
          <span class="text-base leading-none" :style="sp === 'wide' ? { letterSpacing: '0.12em', wordSpacing: '0.16em' } : undefined" aria-hidden="true">Aa Bb</span>
          <span class="text-xs whitespace-nowrap">{{ t(`appearance.spacings.${sp}`) }}</span>
        </button>
      </div>
    </div>

    <div>
      <h3 id="layout-label" class="text-sm font-medium mb-1">{{ t('appearance.layout') }}</h3>
      <p class="text-sm text-muted-foreground mb-3">{{ t('appearance.layout_help') }}</p>
      <div role="radiogroup" aria-labelledby="layout-label" class="grid gap-3 lg:grid-cols-2 max-w-2xl">
        <button
          v-for="l in MAIL_LAYOUTS"
          :key="l"
          type="button"
          role="radio"
          :aria-checked="mailLayout === l"
          :data-testid="`layout-${l}`"
          :class="cn(
            'flex flex-col gap-3 rounded-md border p-3 text-left',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            mailLayout === l ? 'border-primary bg-primary/5 dark:bg-primary/10' : 'bg-card hover:bg-muted',
          )"
          @click="mailLayout = l"
        >
          <!-- A small drawing of the layout: one list, or three columns. -->
          <span class="flex h-14 gap-1 rounded border bg-background p-1" aria-hidden="true">
            <template v-if="l === 'classic'">
              <span class="flex flex-1 flex-col gap-1">
                <span v-for="i in 4" :key="i" class="h-2 rounded-sm bg-muted-foreground/25" />
              </span>
            </template>
            <template v-else>
              <span class="flex w-1/5 flex-col gap-1 rounded-sm bg-muted p-0.5">
                <span v-for="i in 3" :key="i" class="h-1.5 rounded-sm bg-muted-foreground/25" />
              </span>
              <span class="flex w-1/3 flex-col gap-1">
                <span v-for="i in 4" :key="i" :class="['h-2 rounded-sm', i === 1 ? 'bg-primary/40' : 'bg-muted-foreground/25']" />
              </span>
              <span class="flex flex-1 flex-col gap-1 rounded-sm border p-1">
                <span class="h-2 w-2/3 rounded-sm bg-muted-foreground/40" />
                <span v-for="i in 2" :key="i" class="h-1.5 rounded-sm bg-muted-foreground/20" />
              </span>
            </template>
          </span>
          <span>
            <span :class="['block text-sm font-medium', mailLayout === l ? 'text-primary dark:text-foreground' : '']">{{ t(`appearance.layout_${l}`) }}</span>
            <span class="block text-xs text-muted-foreground" data-wrap-ok>{{ t(`appearance.layout_${l}_help`) }}</span>
          </span>
        </button>
      </div>
      <p v-if="mailLayout === 'folders'" class="mt-3 max-w-2xl text-sm text-muted-foreground">
        {{ t('appearance.layout_folders_note') }}
      </p>
      <p class="mt-2 max-w-2xl text-xs text-muted-foreground" data-testid="layout-unsorted-note">
        * {{ t('appearance.layout_unsorted_note') }}
      </p>
    </div>
  </Card>

  <Card class="p-4 sm:p-6 space-y-4" data-testid="settings-keyboard">
    <h2 class="text-lg font-semibold">{{ t('shortcuts.settings_title') }}</h2>
    <label class="flex items-start gap-2 text-sm">
      <input
        v-model="singleKeyShortcuts"
        type="checkbox"
        class="mt-1"
        aria-describedby="single-key-help"
        aria-labelledby="single-key-label"
      />
      <span>
        <span id="single-key-label">{{ t('shortcuts.single_key') }}</span>
        <span id="single-key-help" class="block max-w-2xl text-xs text-muted-foreground">{{ t('shortcuts.single_key_help') }}</span>
      </span>
    </label>
    <Button variant="outline" size="sm" @click="shortcutsHelpOpen = true">{{ t('shortcuts.show_all') }}</Button>
  </Card>

  <p class="text-xs text-muted-foreground">{{ t('general.saved_note') }}</p>
  </div>
</template>
