import { computed } from 'vue'
import { mailLayout } from '@/lib/mailLayout'
import { atLeastLg } from '@/composables/useWidth'

// The Library route shows the layout chosen in Settings > General. Three
// columns need room, so a narrow window keeps the classic list (and its
// separate email page) until it is wide again.
export const showFolders = computed(() => mailLayout.value === 'folders' && atLeastLg.value)

export const loadClassicLibrary = () => import('@/pages/LibraryPage.vue')
export const loadFolderLibrary = () => import('@/components/FolderLibrary.vue')

/** The route's loader. It starts on the chosen layout's code at the same time
 *  as LibraryHome's, instead of only once LibraryHome has rendered, which
 *  saves a round of chunk loading before the list can be fetched. */
export function loadLibraryHome() {
  void (showFolders.value ? loadFolderLibrary() : loadClassicLibrary())
  return import('@/pages/LibraryHome.vue')
}
