<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, RouterView } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Sidebar,
  SidebarHeader,
  SidebarTitle,
  SidebarContent,
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
} from '@/components/ui/sidebar'

const { t } = useI18n()

// Grouped so related pages sit together: what you set once (Preferences),
// keeping the archive in shape (Library), and what can see or leave this
// computer (Privacy & AI). About stays last on its own.
const groups = computed(() => [
  {
    key: 'preferences',
    label: t('settings.group.preferences'),
    items: [
      { name: 'settings-general', label: t('settings.section.general') },
      { name: 'settings-accessibility', label: t('settings.section.accessibility') },
      { name: 'settings-reading', label: t('settings.section.reading') },
      { name: 'settings-search', label: t('settings.section.search') },
      { name: 'settings-categories', label: t('settings.section.categories') },
      { name: 'settings-my-addresses', label: t('settings.section.my_addresses') },
    ],
  },
  {
    key: 'library',
    label: t('settings.group.library'),
    items: [
      { name: 'settings-maintenance', label: t('settings.section.maintenance') },
      { name: 'settings-duplicates', label: t('settings.section.duplicates') },
      { name: 'settings-flagged', label: t('settings.section.flagged') },
      { name: 'settings-backup', label: t('settings.section.backup') },
    ],
  },
  {
    key: 'privacy',
    label: t('settings.group.privacy'),
    items: [
      { name: 'settings-privacy', label: t('settings.section.privacy') },
      { name: 'settings-agents', label: t('settings.section.agents') },
    ],
  },
  {
    key: 'about',
    label: '',
    items: [{ name: 'settings-about', label: t('settings.section.about') }],
  },
])
</script>

<template>
  <!-- Below md the sections sit above the page as a wrapping row, so the page
       keeps the full width instead of losing a quarter of it to the menu. -->
  <div class="flex flex-col gap-4 md:flex-row md:gap-6">
    <aside class="w-full md:w-56 shrink-0 self-start">
      <Sidebar class="w-full md:w-60">
        <SidebarHeader>
          <SidebarTitle>{{ t('nav.settings') }}</SidebarTitle>
        </SidebarHeader>
        <!-- Below md the groups flow into one wrapping row and drop their
             labels; from md up each group is a labelled block. -->
        <SidebarContent class="flex flex-row flex-wrap gap-y-0.5 md:flex-col md:gap-3">
          <nav v-for="g in groups" :key="g.key" :aria-label="g.label || g.items[0].label" class="contents md:block" :data-testid="`settings-group-${g.key}`">
            <p v-if="g.label" class="hidden md:block px-3 pb-1 text-[0.6875rem] font-medium uppercase tracking-wide text-muted-foreground">
              {{ g.label }}
            </p>
            <hr v-else class="hidden md:block mx-3 mb-2 border-hairline" />
            <SidebarMenu class="contents md:flex">
              <SidebarMenuItem v-for="s in g.items" :key="s.name">
                <RouterLink v-slot="{ isActive, navigate }" :to="{ name: s.name }" custom>
                  <SidebarMenuButton :active="isActive" class="w-auto md:w-full whitespace-nowrap" @click="navigate">
                    {{ s.label }}
                  </SidebarMenuButton>
                </RouterLink>
              </SidebarMenuItem>
            </SidebarMenu>
          </nav>
        </SidebarContent>
      </Sidebar>
    </aside>

    <section class="flex-1 min-w-0">
      <RouterView />
    </section>
  </div>
</template>
