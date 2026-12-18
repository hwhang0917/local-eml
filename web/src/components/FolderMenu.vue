<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ChevronRight, Download, FileArchive, Mail, Mailbox, MailOpen, MoreHorizontal, Pencil, Printer, Tag, Trash2,
} from '@lucide/vue'
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from 'reka-ui'
import CategoryDot from '@/components/ui/CategoryDot.vue'
import type { CategoryOption } from '@/components/ui/CategoryMenu.vue'
import type { ExportFormat } from '@/composables/useSelectionExport'
import { cn } from '@/lib/utils'

// The ⋯ menu of one folder, account or imported file in the folder view: the
// bulk actions on everything it holds, export, rename and delete. It opens
// from its button (shown on hover or focus) or, through `open`, from a
// right-click on the row. The parent does the work and owns the dialogs.

const props = defineProps<{
  /** The folder's shown name, for the button's accessible name. */
  name: string
  readTracking: boolean
  categories: CategoryOption[]
  /** Hidden while mail can't be deleted (a temporary session). */
  canDelete: boolean
  /** Why delete is greyed out (a synced account), or "" when it isn't. */
  deleteBlocked?: string
  /** Where to manage the account instead, shown under deleteBlocked. */
  deleteLink?: string
  /** Keeps the button visible, as in the list header. */
  alwaysVisible?: boolean
  disabled?: boolean
  testid?: string
}>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{
  read: []
  unread: []
  category: [value: string]
  export: [format: ExportFormat]
  rename: []
  delete: []
}>()
const { t } = useI18n()

const EXPORTS: { format: ExportFormat; icon: typeof Download }[] = [
  { format: 'zip', icon: FileArchive },
  { format: 'mbox', icon: Mailbox },
  { format: 'pdf', icon: Printer },
]

const item = 'flex cursor-default select-none items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none '
  + 'data-[highlighted]:bg-accent data-[disabled]:pointer-events-none data-[disabled]:opacity-50'
const panel = 'z-50 min-w-52 rounded-lg border border-hairline bg-background p-1 shadow-lg'
</script>

<template>
  <DropdownMenuRoot v-model:open="open" :modal="false">
    <DropdownMenuTrigger
      :disabled="props.disabled"
      :aria-label="t('folders.menu.button', { name: props.name })"
      :title="t('folders.menu.button', { name: props.name })"
      :data-testid="props.testid ?? 'folder-menu'"
      :class="cn('inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-sm text-muted-foreground',
        'hover:bg-background hover:text-foreground focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
        'data-[state=open]:bg-background data-[state=open]:text-foreground data-[state=open]:opacity-100',
        props.alwaysVisible ? 'border border-hairline bg-pearl' : 'opacity-0 group-hover/row:opacity-100 group-focus-within/row:opacity-100 pointer-coarse:opacity-100')"
      @click.stop
    >
      <MoreHorizontal class="h-4 w-4" />
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent :side-offset="4" align="start" :class="panel" data-testid="folder-menu-content">
        <template v-if="props.readTracking">
          <DropdownMenuItem :class="item" data-testid="folder-menu-read" @select="emit('read')">
            <MailOpen class="h-4 w-4 text-muted-foreground" />{{ t('folders.menu.mark_read') }}
          </DropdownMenuItem>
          <DropdownMenuItem :class="item" data-testid="folder-menu-unread" @select="emit('unread')">
            <Mail class="h-4 w-4 text-muted-foreground" />{{ t('folders.menu.mark_unread') }}
          </DropdownMenuItem>
        </template>
        <DropdownMenuSub>
          <DropdownMenuSubTrigger :class="item" data-testid="folder-menu-category">
            <Tag class="h-4 w-4 text-muted-foreground" />{{ t('folders.menu.categorize') }}
            <ChevronRight class="ml-auto h-4 w-4 text-muted-foreground" />
          </DropdownMenuSubTrigger>
          <DropdownMenuPortal>
            <DropdownMenuSubContent :side-offset="4" :class="panel">
              <DropdownMenuItem v-for="o in props.categories" :key="o.value" :class="item" @select="emit('category', o.value)">
                <CategoryDot :color="o.color" :name="o.label" /><span class="truncate">{{ o.label }}</span>
              </DropdownMenuItem>
            </DropdownMenuSubContent>
          </DropdownMenuPortal>
        </DropdownMenuSub>
        <DropdownMenuSub>
          <DropdownMenuSubTrigger :class="item" data-testid="folder-menu-export">
            <Download class="h-4 w-4 text-muted-foreground" />{{ t('folders.menu.export') }}
            <ChevronRight class="ml-auto h-4 w-4 text-muted-foreground" />
          </DropdownMenuSubTrigger>
          <DropdownMenuPortal>
            <DropdownMenuSubContent :side-offset="4" :class="cn(panel, 'w-72')">
              <DropdownMenuItem
                v-for="it in EXPORTS"
                :key="it.format"
                :class="cn(item, 'items-start gap-2.5')"
                :data-testid="`folder-menu-export-${it.format}`"
                @select="emit('export', it.format)"
              >
                <component :is="it.icon" class="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
                <span class="grid">
                  <span class="font-medium text-foreground">{{ t(`export_selection.format.${it.format}`) }}</span>
                  <span class="text-xs text-muted-foreground">{{ t(`export_selection.format.${it.format}_hint`) }}</span>
                </span>
              </DropdownMenuItem>
            </DropdownMenuSubContent>
          </DropdownMenuPortal>
        </DropdownMenuSub>
        <DropdownMenuSeparator class="my-1 h-px bg-border" />
        <DropdownMenuItem :class="item" data-testid="folder-menu-rename" @select="emit('rename')">
          <Pencil class="h-4 w-4 text-muted-foreground" />{{ t('folders.menu.rename') }}
        </DropdownMenuItem>
        <DropdownMenuItem
          v-if="props.canDelete"
          :class="cn(item, 'items-start', !props.deleteBlocked && 'text-destructive data-[highlighted]:bg-destructive/10')"
          :disabled="!!props.deleteBlocked"
          data-testid="folder-menu-delete"
          @select="emit('delete')"
        >
          <Trash2 class="mt-0.5 h-4 w-4 shrink-0" />
          <span class="grid">
            <span>{{ t('folders.menu.delete') }}</span>
            <span v-if="props.deleteBlocked" class="max-w-56 text-xs text-muted-foreground">{{ props.deleteBlocked }}</span>
          </span>
        </DropdownMenuItem>
        <DropdownMenuItem v-if="props.canDelete && props.deleteBlocked && props.deleteLink" as-child>
          <RouterLink
            :to="props.deleteLink"
            :class="cn(item, 'pl-8 text-xs text-primary underline-offset-2 hover:underline')"
            data-testid="folder-menu-account-link"
          >
            {{ t('folders.menu.manage_account') }}
          </RouterLink>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>
