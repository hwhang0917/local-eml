<script setup lang="ts">
import { computed, nextTick, onMounted, watch, watchEffect } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ref } from 'vue'
import { BookOpen, CircleHelp, Download, Lock, Menu, Monitor } from '@lucide/vue'
import {
  ConfigProvider,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from 'reka-ui'
import { Toaster } from 'vue-sonner'
import 'vue-sonner/style.css'
import { APP_NAME, docsUrl, pageTitle, webToDesktopUrl } from '@/lib/app'
import { DESKTOP_APP_URL, UNKERNEL } from '@/lib/base'

import { useHealth } from '@/composables/useHealth'
import { useUpdate } from '@/composables/useUpdate'
import { stopTour, useTour } from '@/composables/useTour'
import { isAppClosing } from '@/composables/useMailEvents'
import { closePrompt, confirmClose, inAppWindow, startHost } from '@/lib/host'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import { useSession } from '@/composables/useSession'
import { startNewMailWatcher } from '@/composables/useNewMailNotifier'
import ShortcutsHelp from '@/components/ShortcutsHelp.vue'
import { onUndoKeydown } from '@/lib/undo'
import { useEventListener } from '@vueuse/core'
import TokenCommand from '@/components/TokenCommand.vue'
import Button from '@/components/ui/Button.vue'
import { fieldClass } from '@/lib/utils'
import { locked, unlock } from '@/lib/auth'
import { textSize } from '@/lib/textSize'
import { mailLayout } from '@/lib/mailLayout'
import { atLeastLg, atLeastMd, atLeastSm } from '@/composables/useWidth'
import { isMobileDevice } from '@/lib/mobile'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
// Folder view is a three-pane app layout that fills the window height, so it
// gets less vertical padding. Every page shares the same full-width frame and
// side padding (header and main), so switching pages never moves the logo,
// the menu or the page's left edge.
const fullWidth = computed(() => route.name === 'library' && mailLayout.value === 'folders' && atLeastLg.value)
const { online, checking, retry } = useHealth()
const tour = useTour()
const { session } = useSession()
const token = ref('')
const mobileDevice = isMobileDevice()
// The page links need about 600px at S text (more at L/XL, as the widths in
// useWidth scale with it); a narrower window folds them into a menu.
const navFits = computed(() => (largeText.value ? atLeastMd.value : atLeastSm.value))
const activeNav = computed(() => nav.value.find((r) => (r.to === '/' ? route.path === '/' || route.name === 'viewer' : route.path.startsWith(r.to))))
const largeText = computed(() => textSize.value === 'lg' || textSize.value === 'xl')

// New-version banner: hidden on Settings → About, which shows the same
// thing with the install button and progress.
const { status: updateStatus, bannerVisible, snooze: snoozeUpdate, skip: skipUpdate, start: startUpdate } = useUpdate()
onMounted(() => void startUpdate())
const showUpdateBanner = computed(() => bannerVisible.value && route.name !== 'settings-about')

// Listens for new mail the server announces; notifies only when turned on.
onMounted(startNewMailWatcher)

// In the desktop app's own window: new-tab links become app windows, and the
// app asks through closePrompt before it closes.
onMounted(startHost)
const closePromptOpen = computed({
  get: () => closePrompt.value != null,
  set: (open) => {
    if (!open) closePrompt.value = null
  },
})
// The tour's overlay would sit on top of the question.
watch(closePrompt, (p) => {
  if (p) stopTour()
})
const closePromptKind = computed(() => (closePrompt.value?.reason === 'temporary' ? 'exit_temp' : 'close_all'))

// Closing a temporary session's window deletes its mail, so the browser asks
// first ("Leave site?"; a page can't choose the wording). Not when the mail
// is being kept, and not when Exit in the tray menu already asked.
useEventListener(window, 'beforeunload', (e: BeforeUnloadEvent) => {
  // The desktop app's own window asks with a dialog of ours instead.
  if (inAppWindow.value) return
  if (session.value?.mode !== 'temporary' || session.value.session_kept || isAppClosing()) return
  e.preventDefault()
  e.returnValue = ''
})

// Ctrl+Z / Ctrl+Shift+Z for star, read and category changes, on every page.
useEventListener(window, 'keydown', onUndoKeydown)

// Most of the steps point at library controls, so the tour has to run from the
// library route or those steps would highlight nothing.
async function replayTour() {
  if (route.name !== 'library') {
    await router.push({ name: 'library' })
    await nextTick()
  }
  tour.start()
}

const nav = computed(() => [
  { to: '/', label: t('nav.library'), tour: 'library' },
  { to: '/attachments', label: t('nav.attachments'), tour: 'attachments' },
  { to: '/contacts', label: t('nav.contacts'), tour: 'contacts' },
  { to: '/import', label: t('nav.import'), tour: 'import' },
  { to: '/export', label: t('nav.export'), tour: 'export' },
  { to: '/stats', label: t('nav.stats'), tour: 'stats' },
  { to: '/settings', label: t('nav.settings'), tour: 'settings' },
])

const pageName = computed(() => {
  const key = route.meta.titleKey as string | undefined
  return key ? t(key) : ''
})

// Pages with no visible title (the library opens on its toolbar, Import and
// Export on their cards) get a hidden <h1>, so a screen reader's "next
// heading" key and its page outline start at the page's name.
const HIDDEN_H1 = new Set(['library', 'import', 'export'])
const hiddenHeading = computed(() => (HIDDEN_H1.has(String(route.name ?? '')) ? pageName.value : ''))

// A route change swaps the page under the header but leaves focus where it
// was: on the nav link just used, or on <body> when the clicked link went
// away with the old page. Both leave a keyboard or screen reader user back at
// the top of the header. Move focus to the new page's heading (or <main>)
// instead, so the page is announced by name and Tab starts inside it. A page
// that already put focus inside <main> (j/k in the library, a dialog) keeps it.
const mainEl = ref<HTMLElement | null>(null)
router.afterEach((to, from, failure) => {
  if (failure || !from.matched.length || to.path === from.path) return
  void nextTick(() => requestAnimationFrame(() => {
    const main = mainEl.value
    if (!main) return
    const active = document.activeElement
    if (active && active !== document.body && main.contains(active)) return
    main.focus({ preventScroll: true })
    // Many pages render their heading only once their data arrives (the
    // viewer's subject). Hand focus on to it when it shows up, unless the
    // user has moved on in the meantime.
    const start = performance.now()
    const toHeading = () => {
      if (document.activeElement !== main) return
      const h1 = main.querySelector<HTMLElement>('h1')
      if (h1) {
        h1.setAttribute('tabindex', '-1')
        h1.focus({ preventScroll: true })
      } else if (performance.now() - start < 2000) {
        requestAnimationFrame(toHeading)
      }
    }
    toHeading()
  }))
})

function skipToMain(e: Event) {
  e.preventDefault()
  mainEl.value?.focus()
}

watchEffect(() => {
  // EmailDetail owns the title on the viewer route (it writes the subject),
  // and the contact page writes the person's name.
  if (route.name === 'viewer' || route.name === 'contact') return
  document.title = pageTitle(pageName.value)
})
</script>

<template>
  <!-- scroll-body off: reka-ui pads the body to replace the vanishing scrollbar
       when a dropdown locks scroll, but scrollbar-gutter already reserves that
       space — the extra padding was itself the layout shift. -->
  <ConfigProvider :scroll-body="false">
  <!-- No session cookie for this server: shown in place of the app until the
       token from the launcher or `local-eml token` is pasted. -->
  <div v-if="locked" class="min-h-screen flex flex-col items-center justify-center gap-4 px-6 text-center">
    <Lock class="h-10 w-10 text-muted-foreground" aria-hidden="true" />
    <h1 class="text-lg font-semibold">{{ t('auth.title') }}</h1>
    <p class="max-w-xl text-sm text-muted-foreground whitespace-pre-line text-balance break-keep">{{ t('auth.body') }}</p>
    <form class="flex gap-2 w-full max-w-md" @submit.prevent="unlock(token)">
      <input
        v-model="token"
        :class="fieldClass"
        :placeholder="t('auth.placeholder')"
        :aria-label="t('auth.placeholder')"
        autocomplete="off"
        spellcheck="false"
      />
      <Button type="submit" :disabled="!token.trim()">{{ t('auth.submit') }}</Button>
    </form>
    <TokenCommand />
  </div>
  <template v-else>
  <!-- Desktop only, decided by device (lib/mobile.ts), not by window width:
       a desktop window of any width gets the app. -->
  <div v-if="mobileDevice" class="min-h-screen flex flex-col items-center justify-center gap-4 px-6 text-center">
    <Monitor class="h-10 w-10 text-muted-foreground" aria-hidden="true" />
    <h1 class="text-lg font-semibold">{{ t('app.mobile_title') }}</h1>
    <p class="max-w-sm text-sm text-muted-foreground">{{ t('app.mobile_body') }}</p>
  </div>
  <div v-else class="flex min-h-screen flex-col">
    <!-- bg-canvas-parchment: the banners below use translucent tints, so without an
         opaque base the page scrolled under this bar showed through them. -->
    <div class="sticky top-0 z-50 bg-canvas-parchment shadow-sm">
      <div
        v-if="!online"
        class="bg-destructive-solid text-destructive-foreground px-6 py-2 text-sm flex items-center gap-3"
        role="alert"
      >
        <span class="inline-block h-2 w-2 rounded-full bg-current animate-pulse"></span>
        <span class="flex-1">{{ t('app.server_offline') }}</span>
        <button
          type="button"
          :disabled="checking"
          class="px-3 py-1 rounded-sm border border-current/40 hover:bg-current/10 disabled:opacity-50"
          @click="retry"
        >
          {{ checking ? t('app.server_checking') : t('app.server_retry') }}
        </button>
      </div>
      <!-- First stop for Tab: past the header and the library toolbar's
           worth of controls straight to the page. Hidden until focused. -->
      <a
        href="#main"
        class="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-2 focus:z-[100] focus:rounded-md focus:bg-background focus:px-3 focus:py-2
          focus:text-sm focus:font-medium focus:text-foreground focus:shadow-lg focus:outline-none focus:ring-2 focus:ring-ring"
        @click="skipToMain"
      >{{ t('app.skip_to_main') }}</a>
      <header class="bg-black text-white">
        <div :class="['px-4 md:px-6 h-11 flex items-center text-xs whitespace-nowrap', largeText ? 'gap-2 lg:gap-6' : 'gap-3 lg:gap-6']">
          <RouterLink to="/" :aria-label="APP_NAME" class="flex items-center gap-2 rounded-xs font-semibold tracking-tight text-white/90 hover:text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/60">
            <img src="/icon-64.png" srcset="/favicon.png 1x, /icon-64.png 2x" alt="" class="h-6 w-6 rounded-sm" />
            <!-- Below md the name gives its room to the nav; the icon stays. At
                 L/XL text the nav needs that room up to lg. -->
            <span :class="largeText ? 'hidden lg:inline' : 'hidden md:inline'">{{ APP_NAME }}</span>
          </RouterLink>
          <!-- A narrow window: the pages go in a menu, and the button names the
               page you're on. -->
          <DropdownMenuRoot v-if="!navFits">
            <DropdownMenuTrigger
              data-tour="nav-menu"
              :aria-label="t('app.menu')"
              :title="t('app.menu')"
              class="inline-flex min-w-0 items-center gap-1.5 h-7 px-2 rounded-sm text-white/90 hover:text-white hover:bg-white/10
                focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/60"
            >
              <Menu class="h-4 w-4 shrink-0" />
              <span class="truncate">{{ activeNav?.label }}</span>
            </DropdownMenuTrigger>
            <DropdownMenuPortal>
              <DropdownMenuContent
                :side-offset="6"
                align="start"
                class="z-[60] min-w-48 rounded-lg border border-hairline bg-background p-1 shadow-lg"
              >
                <nav :aria-label="t('app.main_nav')">
                  <DropdownMenuItem v-for="r in nav" :key="r.to" as-child>
                    <RouterLink
                      :to="r.to"
                      :aria-current="activeNav?.to === r.to ? 'page' : undefined"
                      :class="['flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none data-[highlighted]:bg-accent',
                        activeNav?.to === r.to ? 'font-semibold text-foreground' : 'text-muted-foreground']"
                    >
                      {{ r.label }}
                    </RouterLink>
                  </DropdownMenuItem>
                </nav>
              </DropdownMenuContent>
            </DropdownMenuPortal>
          </DropdownMenuRoot>
          <nav v-else :aria-label="t('app.main_nav')" class="flex items-center gap-1">
            <RouterLink
              v-for="r in nav"
              :key="r.to"
              :to="r.to"
              :data-tour="r.tour"
              :class="['py-1 rounded-xs text-white/70 hover:text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/60', largeText ? 'px-1.5 lg:px-3' : 'px-2 lg:px-3']"
              active-class="text-white"
            >
              {{ r.label }}
            </RouterLink>
          </nav>
          <a
            :href="docsUrl(locale)"
            target="_blank"
            rel="noopener noreferrer"
            :title="t('app.docs')"
            :aria-label="t('app.docs')"
            class="ml-auto inline-flex items-center justify-center h-7 w-7 rounded-sm text-white/70
              hover:text-white hover:bg-white/10 focus-visible:outline-none focus-visible:ring-2
              focus-visible:ring-white/60"
          >
            <BookOpen class="h-4 w-4" />
          </a>
          <button
            type="button"
            data-tour="help"
            :title="t('tour.replay')"
            :aria-label="t('tour.replay')"
            class="inline-flex items-center justify-center h-7 w-7 rounded-sm text-white/70
              hover:text-white hover:bg-white/10 focus-visible:outline-none focus-visible:ring-2
              focus-visible:ring-white/60"
            @click="replayTour"
          >
            <CircleHelp class="h-4 w-4" />
          </button>
        </div>
      </header>
      <div
        v-if="session?.mode === 'temporary'"
        role="status"
        class="bg-amber-500/15 text-amber-900 dark:text-amber-200 px-6 py-1.5 text-sm text-center"
      >
        {{ t(session.session_kept ? 'app.temporary_banner_kept' : 'app.temporary_banner') }}
        <RouterLink :to="{ name: 'settings-privacy' }" class="ml-1 underline">{{ t('nav.settings') }}</RouterLink>
      </div>
      <div
        v-if="showUpdateBanner"
        role="status"
        data-testid="update-banner"
        class="bg-primary/10 text-foreground px-4 md:px-6 py-1.5 text-sm flex flex-wrap items-center justify-center gap-x-3 gap-y-1"
      >
        <span class="inline-flex items-center gap-1.5 min-w-0">
          <Download class="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
          <span class="break-keep">{{ t('app.update_banner', { v: updateStatus?.latest }) }}</span>
        </span>
        <span class="inline-flex flex-wrap items-center gap-x-3 gap-y-1">
          <RouterLink
            :to="{ name: 'settings-about', hash: '#update' }"
            class="font-medium text-primary underline underline-offset-2"
          >{{ t(updateStatus?.can_install ? 'app.update_banner_install' : 'app.update_banner_details') }}</RouterLink>
          <button type="button" class="text-muted-foreground hover:text-foreground hover:underline" @click="snoozeUpdate">
            {{ t('app.update_banner_later') }}
          </button>
          <button type="button" class="text-muted-foreground hover:text-foreground hover:underline" @click="skipUpdate">
            {{ t('app.update_banner_skip') }}
          </button>
        </span>
      </div>
      <div
        v-if="session?.demo"
        role="status"
        class="bg-sky-500/15 text-sky-950 dark:text-sky-100 px-6 py-1.5 text-sm text-center"
      >
        <template v-if="session.web_app">
          {{ t('app.webapp_banner') }}
          <RouterLink :to="{ name: 'export' }" class="ml-1 underline">{{ t('app.webapp_export') }}</RouterLink>
          <span aria-hidden="true"> · </span>
          <a :href="webToDesktopUrl(locale)" target="_blank" rel="noopener noreferrer" class="underline">{{ t('app.webapp_move') }}</a>
          <span aria-hidden="true"> · </span>
        </template>
        <template v-else>
          {{ t(session.demo_own_files ? 'app.demo_banner_own' : 'app.demo_banner') }}
        </template>
        <a :href="DESKTOP_APP_URL" target="_top" class="ml-1 underline">{{ t('app.demo_download') }}</a>
      </div>
    </div>
    <div
      v-if="session?.demo"
      aria-hidden="true"
      class="fixed bottom-3 right-3 z-50 pointer-events-none select-none rounded-md bg-sky-600/90 px-2.5 py-1 text-xs font-semibold tracking-widest text-white shadow"
    >
      {{ t(session.web_app ? 'app.webapp_badge' : 'app.demo_badge') }}
    </div>
    <main id="main" ref="mainEl" tabindex="-1" :class="['flex-1 w-full px-4 md:px-6 outline-none', fullWidth ? 'py-4' : 'py-6 md:py-10']">
      <h1 v-if="hiddenHeading" class="sr-only">{{ hiddenHeading }}</h1>
      <RouterView />
    </main>
    <footer
      v-if="session?.demo"
      class="border-t border-border px-6 sm:px-32 py-3 text-xs text-muted-foreground text-center"
    >
      <p v-if="session.web_app" class="mb-1.5 text-amber-700 dark:text-amber-300">
        {{ t('app.webapp_footer_warning') }}
        <RouterLink :to="{ name: 'export' }" class="underline">{{ t('app.webapp_export') }}</RouterLink>
        <span aria-hidden="true"> · </span>
        <a :href="webToDesktopUrl(locale)" target="_blank" rel="noopener noreferrer" class="underline">{{ t('app.webapp_move') }}</a>
      </p>
      {{ t('app.demo_footer') }}
      <a :href="UNKERNEL.url" target="_blank" rel="noopener noreferrer" class="underline">unkernel</a>
      ({{ UNKERNEL.license }}) ·
      <RouterLink :to="{ name: 'settings-about', hash: '#attributions' }" class="underline">{{ t('settings.section.attributions') }}</RouterLink>
    </footer>
  </div>
  </template>

  <ShortcutsHelp />
  <Toaster position="bottom-right" rich-colors close-button />
    <ConfirmDialog
      v-model:open="closePromptOpen"
      :title="t(`app.${closePromptKind}_title`)"
      :description="t(`app.${closePromptKind}_body`, { n: closePrompt?.windows ?? 0 })"
      :confirm-label="t(`app.${closePromptKind}_confirm`)"
      :cancel-label="t('app.close_cancel')"
      :destructive="closePromptKind === 'exit_temp'"
      @confirm="confirmClose"
    />
  </ConfigProvider>
</template>
