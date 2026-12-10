import { createRouter, createWebHistory } from 'vue-router'
import { trackLibraryEntry } from '@/lib/libraryReturn'
import { APP_BASE } from '@/lib/base'

const routes = [
  { path: '/', name: 'library', component: () => import('@/pages/LibraryHome.vue'), meta: { titleKey: 'nav.library' } },
  { path: '/email/:sha', name: 'viewer', component: () => import('@/pages/ViewerPage.vue'), props: true, meta: { titleKey: 'nav.viewer' } },
  { path: '/attachments', name: 'attachments', component: () => import('@/pages/AttachmentsPage.vue'), meta: { titleKey: 'nav.attachments' } },
  { path: '/contacts', name: 'contacts', component: () => import('@/pages/ContactsPage.vue'), meta: { titleKey: 'nav.contacts' } },
  // The address rides in the query: a path ending in ".com" would look like
  // a file to the server and 404 on reload.
  { path: '/contacts/person', name: 'contact', component: () => import('@/pages/ContactPage.vue'), meta: { titleKey: 'nav.contacts' } },
  { path: '/import', name: 'import', component: () => import('@/pages/ImportPage.vue'), meta: { titleKey: 'nav.import' } },
  { path: '/export', name: 'export', component: () => import('@/pages/ExportPage.vue'), meta: { titleKey: 'nav.export' } },
  { path: '/ask', name: 'ask', component: () => import('@/pages/AskPage.vue'), meta: { titleKey: 'nav.ask' } },
  { path: '/stats', name: 'stats', component: () => import('@/pages/StatsPage.vue'), meta: { titleKey: 'nav.stats' } },
  {
    path: '/settings',
    component: () => import('@/pages/settings/SettingsLayout.vue'),
    meta: { titleKey: 'nav.settings' },
    children: [
      { path: '', redirect: { name: 'settings-about' } },
      { path: 'about', name: 'settings-about', component: () => import('@/pages/settings/AboutPage.vue'), meta: { titleKey: 'settings.section.about' } },
      { path: 'categories', name: 'settings-categories', component: () => import('@/pages/settings/CategoriesPage.vue'), meta: { titleKey: 'settings.section.categories' } },
      { path: 'appearance', name: 'settings-appearance', component: () => import('@/pages/settings/AppearancePage.vue'), meta: { titleKey: 'settings.section.appearance' } },
      { path: 'locale', name: 'settings-locale', component: () => import('@/pages/settings/LocalePage.vue'), meta: { titleKey: 'settings.section.locale' } },
      { path: 'my-addresses', name: 'settings-my-addresses', component: () => import('@/pages/settings/MyAddressesPage.vue'), meta: { titleKey: 'settings.section.my_addresses' } },
      { path: 'reading', name: 'settings-reading', component: () => import('@/pages/settings/ReadingPage.vue'), meta: { titleKey: 'settings.section.reading' } },
      { path: 'restore', name: 'settings-restore', component: () => import('@/pages/settings/RestorePage.vue'), meta: { titleKey: 'settings.section.restore' } },
      { path: 'ai', name: 'settings-ai', component: () => import('@/pages/settings/LocalAIPage.vue'), meta: { titleKey: 'settings.section.ai' } },
      { path: 'agents', name: 'settings-agents', component: () => import('@/pages/settings/AgentsPage.vue'), meta: { titleKey: 'settings.section.agents' } },
      { path: 'privacy', name: 'settings-privacy', component: () => import('@/pages/settings/PrivacyPage.vue'), meta: { titleKey: 'settings.section.privacy' } },
      { path: 'duplicates', name: 'settings-duplicates', component: () => import('@/pages/settings/DuplicatesPage.vue'), meta: { titleKey: 'settings.section.duplicates' } },
      { path: 'flagged', name: 'settings-flagged', component: () => import('@/pages/settings/FlaggedPage.vue'), meta: { titleKey: 'settings.section.flagged' } },
      { path: 'advanced', name: 'settings-advanced', component: () => import('@/pages/settings/AdvancedPage.vue'), meta: { titleKey: 'settings.section.advanced' } },
      { path: 'attributions', name: 'settings-attributions', component: () => import('@/pages/settings/AttributionsPage.vue'), meta: { titleKey: 'settings.section.attributions' } },
      // An unknown section keeps the settings sidebar, so the right one is a click away.
      { path: ':pathMatch(.*)*', name: 'settings-not-found', component: () => import('@/pages/NotFoundPage.vue'), props: { kind: 'settings' }, meta: { titleKey: 'not_found.title' } },
    ],
  },
  { path: '/:pathMatch(.*)*', name: 'not-found', component: () => import('@/pages/NotFoundPage.vue'), meta: { titleKey: 'not_found.title' } },
]

export const router = createRouter({
  history: createWebHistory(APP_BASE),
  routes,
})

trackLibraryEntry(router)
