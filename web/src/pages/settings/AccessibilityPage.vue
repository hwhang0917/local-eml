<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { TEXT_SIZES, textSize, type TextSize } from '@/lib/textSize'
import { FONT_FAMILY, READING_FONTS, READING_SPACINGS, loadReadingFont, readingFont, readingSpacing } from '@/lib/readingFont'
import { COLOR_VISIONS, colorVision, type ColorVision } from '@/lib/colorVision'
import { shortcutsHelpOpen, singleKeyShortcuts } from '@/lib/keys'
import { CATEGORY_COLORS } from '@/lib/categories'
import CategoryDot from '@/components/ui/CategoryDot.vue'
import Swatch from '@/components/charts/Swatch.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { cn } from '@/lib/utils'

// Everything that makes the app easier to see, read or operate, on one page.
// Like General, it is all kept in this browser's localStorage.
const { t } = useI18n()

// Each option's "Aa" is drawn at its own size relative to the current one, so
// the row reads as a scale wherever it is set.
const sample: Record<TextSize, string> = {
  xs: 'text-xs',
  sm: 'text-sm',
  md: 'text-base',
  lg: 'text-lg',
  xl: 'text-xl',
}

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
</script>

<template>
  <div class="space-y-6">
  <Card class="p-4 sm:p-6 space-y-6" data-testid="settings-text">
    <h2 class="text-lg font-semibold">{{ t('accessibility.text_title') }}</h2>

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
  </Card>

  <Card class="p-4 sm:p-6" data-testid="settings-color-vision">
    <div>
      <h2 id="color-vision-label" class="text-lg font-semibold mb-1">{{ t('appearance.color_vision') }}</h2>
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
