import { createRouter, createWebHistory } from 'vue-router'
import { trackLibraryEntry } from '@/lib/libraryReturn'
import { APP_BASE } from '@/lib/base'
import { loadLibraryHome } from '@/pages/libraryLayouts'

const routes = [
  { path: '/', name: 'library', component: loadLibraryHome, meta: { titleKey: 'nav.library' } },
  { path: '/email/:sha', name: 'viewer', component: () => import('@/pages/ViewerPage.vue'), props: true, meta: { titleKey: 'nav.viewer' } },
  { path: '/attachments', name: 'attachments', component: () => import('@/pages/AttachmentsPage.vue'), meta: { titleKey: 'nav.attachments' } },
  { path: '/contacts', name: 'contacts', component: () => import('@/pages/ContactsPage.vue'), meta: { titleKey: 'nav.contacts' } },
  // The address rides in the query: a path ending in ".com" would look like
  // a file to the server and 404 on reload.
  { path: '/contacts/person', name: 'contact', component: () => import('@/pages/ContactPage.vue'), meta: { titleKey: 'nav.contacts' } },
  { path: '/import', name: 'import', component: () => import('@/pages/ImportPage.vue'), meta: { titleKey: 'nav.import' } },
  { path: '/export', name: 'export', component: () => import('@/pages/ExportPage.vue'), meta: { titleKey: 'nav.export' } },
  { path: '/stats', name: 'stats', component: () => import('@/pages/StatsPage.vue'), meta: { titleKey: 'nav.stats' } },
  {
    path: '/settings',
    component: () => import('@/pages/settings/SettingsLayout.vue'),
    meta: { titleKey: 'nav.settings' },
    children: [
      { path: '', redirect: { name: 'settings-general' } },
      { path: 'general', name: 'settings-general', component: () => import('@/pages/settings/GeneralPage.vue'), meta: { titleKey: 'settings.section.general' } },
      { path: 'accessibility', name: 'settings-accessibility', component: () => import('@/pages/settings/AccessibilityPage.vue'), meta: { titleKey: 'settings.section.accessibility' } },
      { path: 'reading', name: 'settings-reading', component: () => import('@/pages/settings/ReadingPage.vue'), meta: { titleKey: 'settings.section.reading' } },
      { path: 'search', name: 'settings-search', component: () => import('@/pages/settings/SearchPage.vue'), meta: { titleKey: 'settings.section.search' } },
      { path: 'categories', name: 'settings-categories', component: () => import('@/pages/settings/CategoriesPage.vue'), meta: { titleKey: 'settings.section.categories' } },
      { path: 'my-addresses', name: 'settings-my-addresses', component: () => import('@/pages/settings/MyAddressesPage.vue'), meta: { titleKey: 'settings.section.my_addresses' } },
      { path: 'maintenance', name: 'settings-maintenance', component: () => import('@/pages/settings/MaintenancePage.vue'), meta: { titleKey: 'settings.section.maintenance' } },
      { path: 'duplicates', name: 'settings-duplicates', component: () => import('@/pages/settings/DuplicatesPage.vue'), meta: { titleKey: 'settings.section.duplicates' } },
      { path: 'flagged', name: 'settings-flagged', component: () => import('@/pages/settings/FlaggedPage.vue'), meta: { titleKey: 'settings.section.flagged' } },
      { path: 'backup', name: 'settings-backup', component: () => import('@/pages/settings/BackupPage.vue'), meta: { titleKey: 'settings.section.backup' } },
      { path: 'privacy', name: 'settings-privacy', component: () => import('@/pages/settings/PrivacyPage.vue'), meta: { titleKey: 'settings.section.privacy' } },
      { path: 'agents', name: 'settings-agents', component: () => import('@/pages/settings/AgentsPage.vue'), meta: { titleKey: 'settings.section.agents' } },
      { path: 'about', name: 'settings-about', component: () => import('@/pages/settings/AboutPage.vue'), meta: { titleKey: 'settings.section.about' } },
      // Pages merged in the settings regroup. Old links and bookmarks still land
      // on the section that now holds them.
      { path: 'appearance', redirect: { name: 'settings-general' } },
      { path: 'locale', redirect: { name: 'settings-general' } },
      { path: 'advanced', redirect: { name: 'settings-maintenance' } },
      { path: 'attributions', redirect: { name: 'settings-about', hash: '#attributions' } },
      { path: 'restore', redirect: { name: 'settings-backup', hash: '#restore' } },
      // An unknown section keeps the settings sidebar, so the right one is a click away.
      { path: ':pathMatch(.*)*', name: 'settings-not-found', component: () => import('@/pages/NotFoundPage.vue'), props: { kind: 'settings' }, meta: { titleKey: 'not_found.title' } },
    ],
  },
  { path: '/:pathMatch(.*)*', name: 'not-found', component: () => import('@/pages/NotFoundPage.vue'), meta: { titleKey: 'not_found.title' } },
]

export const router = createRouter({
  history: createWebHistory(APP_BASE),
  routes,
  // Only a #hash scrolls (e.g. /settings/about#attributions); other moves keep
  // today's behaviour, where each page handles its own scroll.
  scrollBehavior(to) {
    // A jump, not a glide, when the OS asks for less motion.
    if (to.hash) return { el: to.hash, behavior: reducedMotion() ? 'auto' : 'smooth' }
    return undefined
  },
})

trackLibraryEntry(router)

function reducedMotion(): boolean {
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}
