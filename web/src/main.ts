import { createApp } from 'vue'
import App from './App.vue'
import { router } from './router'
import { i18n, i18nReady } from './i18n'
import { APP_NAME, REPO_URL } from './lib/app'
import { APP_VERSION } from './version'
import { applyTextSize } from './lib/textSize'
import { applyTheme } from './lib/theme'
import { applyReadingAids } from './lib/readingFont'
import { installDownloadLinks } from './lib/download'
import { toast } from 'vue-sonner'
import './style.css'

// Easter egg for whoever opens F12.
console.log(
  `%c📮 ${APP_NAME}%c v${APP_VERSION}%c\nYour mail, your disk, your business.\n%c⭐ ${REPO_URL}`,
  'font-size:20px;font-weight:700;padding:6px 10px;border-radius:6px;background:linear-gradient(135deg,#1e293b,#0f172a);color:#f8fafc;',
  'font-size:12px;margin-left:8px;color:#94a3b8;',
  'font-size:12px;color:#64748b;line-height:2;',
  'font-size:12px;color:#3b82f6;',
)

applyTextSize()
applyTheme()
applyReadingAids()
installDownloadLinks((err) => toast.error(i18n.global.t('download.failed'), { description: String(err) }))

// Mount after the saved locale's messages arrive, so the first paint isn't English.
i18nReady.then(() => createApp(App).use(router).use(i18n).mount('#app'))
