import fs from 'node:fs'
import path from 'node:path'
import { defineConfig, type HeadConfig } from 'vitepress'

const repo = 'https://github.com/hwhang0917/local-eml'
// The landing page (docs/intro) is served at the site root; the docs live
// under /docs/ beside it. Screenshots are referenced from the landing page
// so they exist once.
const site = 'https://local-eml.runfridge.dev/'

const docsUrl = `${site}docs/`

// Locale folder -> hreflang, og:locale, and the landing page's language code
// (which names its social card image, docs/intro/img/og/<code>.jpg).
const seoLocales = {
  '': { hreflang: 'en', og: 'en_US', card: 'en' },
  'ko/': { hreflang: 'ko', og: 'ko_KR', card: 'ko' },
  'ja/': { hreflang: 'ja', og: 'ja_JP', card: 'ja' },
  'zh/': { hreflang: 'zh-CN', og: 'zh_CN', card: 'zh-CN' },
}

function splitLocale(relativePath: string) {
  const m = relativePath.match(/^(ko|ja|zh)\//)
  const prefix = m ? m[0] : ''
  return { prefix, rest: relativePath.slice(prefix.length) }
}

// 'ko/how-to/x.md' -> 'ko/how-to/x', 'ko/index.md' -> 'ko/' (clean URLs).
const pageUrl = (rel: string) => rel.replace(/(^|\/)index\.md$/, '$1').replace(/\.md$/, '')

// Pages without a description in their front matter get their opening
// text (paragraphs and list items before anything else), cut to about one
// search-result snippet. CJK characters are wider, so those get fewer.
function firstParagraph(file: string, max: number): string | undefined {
  let src: string
  try {
    src = fs.readFileSync(file, 'utf8')
  } catch {
    return undefined
  }
  src = src.replace(/^---\n[\s\S]*?\n---\n/, '')
  const blocks = src
    .split(/\n\s*\n/)
    .map((b) => b.trim())
    .filter((b) => b && !/^(#|\||>|!\[|<|```|:::)/.test(b))
  let para = ''
  for (const b of blocks) {
    para += ' ' + b.replace(/^\s*([-*+]|\d+\.) /gm, '')
    // One paragraph is enough unless it is only a lead-in to a list.
    if (!/[:：]$/.test(b) && para.length > 40) break
  }
  if (!para.trim()) return undefined
  const text = para
    .replace(/!\[[^\]]*\]\([^)]*\)/g, '')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/<(https?:[^>]+)>/g, '$1')
    .replace(/<[^>]+>/g, '')
    .replace(/(\*\*|__|\*|`)/g, '')
    .replace(/\s+/g, ' ')
    .trim()
  return clip(text, max)
}

function clip(text: string, max: number) {
  if (text.length <= max) return text
  const cut = text.slice(0, max)
  // Prefer ending at a sentence, then at a space (CJK text may have none).
  const end = Math.max(cut.lastIndexOf('. '), cut.lastIndexOf('。'))
  if (end > max * 0.5) return cut.slice(0, end + 1)
  const sp = cut.lastIndexOf(' ')
  return (sp > max * 0.6 ? cut.slice(0, sp) : cut).replace(/[,，、:：;]$/, '') + '…'
}

const howto = {
  en: [
    { text: 'Open .eml files', link: '/how-to/open-eml-files' },
    { text: 'View a Google Takeout .mbox', link: '/how-to/takeout-mbox' },
    { text: 'Open a .pst without Outlook', link: '/how-to/pst-without-outlook' },
    { text: 'Free up Gmail storage', link: '/how-to/free-up-gmail' },
  ],
  ko: [
    { text: '.eml 파일 열기', link: '/ko/how-to/open-eml-files' },
    { text: 'Google 테이크아웃 .mbox 보기', link: '/ko/how-to/takeout-mbox' },
    { text: 'Outlook 없이 .pst 열기', link: '/ko/how-to/pst-without-outlook' },
    { text: 'Gmail 용량 확보하기', link: '/ko/how-to/free-up-gmail' },
  ],
  ja: [
    { text: '.emlファイルを開く', link: '/ja/how-to/open-eml-files' },
    { text: 'Google データエクスポートの.mboxを見る', link: '/ja/how-to/takeout-mbox' },
    { text: 'Outlookなしで.pstを開く', link: '/ja/how-to/pst-without-outlook' },
    { text: 'Gmailの容量を空ける', link: '/ja/how-to/free-up-gmail' },
  ],
  zh: [
    { text: '打开 .eml 文件', link: '/zh/how-to/open-eml-files' },
    { text: '查看 Google 导出的 .mbox', link: '/zh/how-to/takeout-mbox' },
    { text: '不用 Outlook 打开 .pst', link: '/zh/how-to/pst-without-outlook' },
    { text: '释放 Gmail 存储空间', link: '/zh/how-to/free-up-gmail' },
  ],
}

// The guide is grouped by what you're trying to do. Each locale lists the
// same pages in the same order; only the labels differ.
const groups = {
  en: [
    { text: 'Getting started', items: [
      { text: 'Install', link: '/install' },
      { text: 'Web version and demo', link: '/web-version' },
    ] },
    { text: 'How-to guides', items: howto.en },
    { text: 'Using Local Eml', items: [
      { text: 'Importing mail', link: '/import' },
      { text: 'Receiving new mail', link: '/sync' },
      { text: 'Searching', link: '/search' },
      { text: 'Reading and organizing', link: '/library' },
      { text: 'Attachments', link: '/attachments' },
      { text: 'Contacts', link: '/contacts' },
      { text: 'Library stats', link: '/stats' },
      { text: 'Spam & phishing', link: '/spam-phishing' },
      { text: 'AI agents (MCP)', link: '/ai-agents' },
    ] },
    { text: 'Keeping your mail safe', items: [
      { text: 'Export and backup', link: '/backup' },
      { text: 'Privacy & your data', link: '/privacy' },
      { text: 'Terms of use', link: '/terms' },
      { text: 'Network connections', link: '/network' },
      { text: 'Read-only by design', link: '/read-only' },
    ] },
    { text: 'Reference', items: [
      { text: 'Settings', link: '/settings' },
      { text: 'Command line', link: '/cli' },
      { text: 'Troubleshooting', link: '/troubleshooting' },
      { text: 'Performance', link: '/performance' },
    ] },
  ],
  ko: [
    { text: '시작하기', items: [
      { text: '설치', link: '/ko/install' },
      { text: '웹 버전과 데모', link: '/ko/web-version' },
    ] },
    { text: '따라하기', items: howto.ko },
    { text: '사용하기', items: [
      { text: '메일 가져오기', link: '/ko/import' },
      { text: '새 메일 받기', link: '/ko/sync' },
      { text: '검색', link: '/ko/search' },
      { text: '메일 읽기와 정리', link: '/ko/library' },
      { text: '첨부파일', link: '/ko/attachments' },
      { text: '연락처', link: '/ko/contacts' },
      { text: '라이브러리 통계', link: '/ko/stats' },
      { text: '스팸·피싱', link: '/ko/spam-phishing' },
      { text: 'AI 에이전트 (MCP)', link: '/ko/ai-agents' },
    ] },
    { text: '메일 지키기', items: [
      { text: '내보내기와 백업', link: '/ko/backup' },
      { text: '개인정보와 데이터', link: '/ko/privacy' },
      { text: '이용 약관', link: '/ko/terms' },
      { text: '네트워크 연결', link: '/ko/network' },
      { text: '설계부터 읽기 전용', link: '/ko/read-only' },
    ] },
    { text: '참고', items: [
      { text: '설정', link: '/ko/settings' },
      { text: '명령어', link: '/ko/cli' },
      { text: '문제 해결', link: '/ko/troubleshooting' },
      { text: '성능', link: '/ko/performance' },
    ] },
  ],
  ja: [
    { text: 'はじめに', items: [
      { text: 'インストール', link: '/ja/install' },
      { text: 'Web版とデモ', link: '/ja/web-version' },
    ] },
    { text: '手順ガイド', items: howto.ja },
    { text: '使い方', items: [
      { text: 'メールのインポート', link: '/ja/import' },
      { text: '新着メールの受信', link: '/ja/sync' },
      { text: '検索', link: '/ja/search' },
      { text: 'メールを読む・整理する', link: '/ja/library' },
      { text: '添付ファイル', link: '/ja/attachments' },
      { text: '連絡先', link: '/ja/contacts' },
      { text: 'ライブラリの統計', link: '/ja/stats' },
      { text: '迷惑メール・フィッシング', link: '/ja/spam-phishing' },
      { text: 'AIエージェント（MCP）', link: '/ja/ai-agents' },
    ] },
    { text: 'メールを守る', items: [
      { text: 'エクスポートとバックアップ', link: '/ja/backup' },
      { text: 'プライバシーとデータ', link: '/ja/privacy' },
      { text: '利用規約', link: '/ja/terms' },
      { text: 'ネットワーク接続', link: '/ja/network' },
      { text: '設計から読み取り専用', link: '/ja/read-only' },
    ] },
    { text: 'リファレンス', items: [
      { text: '設定', link: '/ja/settings' },
      { text: 'コマンドライン', link: '/ja/cli' },
      { text: 'トラブルシューティング', link: '/ja/troubleshooting' },
      { text: 'パフォーマンス', link: '/ja/performance' },
    ] },
  ],
  zh: [
    { text: '开始使用', items: [
      { text: '安装', link: '/zh/install' },
      { text: '网页版和演示', link: '/zh/web-version' },
    ] },
    { text: '操作指南', items: howto.zh },
    { text: '使用 Local Eml', items: [
      { text: '导入邮件', link: '/zh/import' },
      { text: '接收新邮件', link: '/zh/sync' },
      { text: '搜索', link: '/zh/search' },
      { text: '阅读与整理', link: '/zh/library' },
      { text: '附件', link: '/zh/attachments' },
      { text: '联系人', link: '/zh/contacts' },
      { text: '邮件库统计', link: '/zh/stats' },
      { text: '垃圾邮件与钓鱼', link: '/zh/spam-phishing' },
      { text: 'AI 智能体（MCP）', link: '/zh/ai-agents' },
    ] },
    { text: '保护你的邮件', items: [
      { text: '导出与备份', link: '/zh/backup' },
      { text: '隐私与数据', link: '/zh/privacy' },
      { text: '使用条款', link: '/zh/terms' },
      { text: '网络连接', link: '/zh/network' },
      { text: '从设计上只读', link: '/zh/read-only' },
    ] },
    { text: '参考', items: [
      { text: '设置', link: '/zh/settings' },
      { text: '命令行', link: '/zh/cli' },
      { text: '故障排除', link: '/zh/troubleshooting' },
      { text: '性能', link: '/zh/performance' },
    ] },
  ],
}

// VitePress's default heading slug, plus a final NFC step. The default
// decomposes text (NFKD), so a Korean or Japanese heading got an id made of
// loose jamo or split kana, and a link typed as #임시-세션 never matched it.
const rControl = /[\u0000-\u001f]/g
const rSpecial = /[\s~`!@#$%^&*()\-_+=[\]{}|\\;:"'“”‘’<>,.?/]+/g
const rCombining = /[\u0300-\u036F]/g
function slugify(str: string): string {
  return str
    .normalize('NFKD')
    .replace(rCombining, '')
    .replace(rControl, '')
    .replace(rSpecial, '-')
    .replace(/-{2,}/g, '-')
    .replace(/^-+|-+$/g, '')
    .replace(/^(\d)/, '_$1')
    .toLowerCase()
    .normalize('NFC')
}

export default defineConfig({
  base: '/docs/',
  title: 'Local Eml',
  cleanUrls: true,
  // The app's own address is a link worth keeping even though no public
  // checker can resolve it.
  ignoreDeadLinks: [/^http:\/\/localhost/],
  head: [['link', { rel: 'icon', href: '/docs/icon.png' }]],
  markdown: { anchor: { slugify } },

  // /docs/sitemap.xml, with hreflang links between the four languages. The
  // Pages workflow merges it into the site-wide /sitemap.xml.
  sitemap: { hostname: docsUrl },

  transformPageData(pageData, { siteConfig }) {
    const fm = pageData.frontmatter
    if (fm.layout === 'home' && fm.hero?.text && !fm.title) pageData.title = fm.hero.text
    if (!pageData.description) {
      pageData.description =
        (fm.layout === 'home' && fm.hero?.tagline) ||
        firstParagraph(path.join(siteConfig.srcDir, pageData.relativePath), splitLocale(pageData.relativePath).prefix ? 110 : 160) ||
        ''
    }
  },

  // Canonical URL, hreflang links and social cards for every page.
  transformHead({ pageData, siteData, title, description }) {
    if (pageData.isNotFound || pageData.relativePath === '404.md') return
    const { prefix, rest } = splitLocale(pageData.relativePath)
    const here = seoLocales[prefix as keyof typeof seoLocales]
    const url = docsUrl + pageUrl(pageData.relativePath)
    const image = `${site}img/og/${here.card}.jpg`
    const desc = description || siteData.description
    const head: HeadConfig[] = [['link', { rel: 'canonical', href: url }]]
    for (const [p, o] of Object.entries(seoLocales)) {
      head.push(['link', { rel: 'alternate', hreflang: o.hreflang, href: docsUrl + pageUrl(p + rest) }])
    }
    head.push(['link', { rel: 'alternate', hreflang: 'x-default', href: docsUrl + pageUrl(rest) }])
    head.push(
      ['meta', { property: 'og:type', content: 'article' }],
      ['meta', { property: 'og:site_name', content: 'Local Eml' }],
      ['meta', { property: 'og:url', content: url }],
      ['meta', { property: 'og:title', content: title }],
      ['meta', { property: 'og:description', content: desc }],
      ['meta', { property: 'og:locale', content: here.og }],
      ['meta', { property: 'og:image', content: image }],
      ['meta', { property: 'og:image:width', content: '1200' }],
      ['meta', { property: 'og:image:height', content: '630' }],
      ['meta', { name: 'twitter:card', content: 'summary_large_image' }],
      ['meta', { name: 'twitter:title', content: title }],
      ['meta', { name: 'twitter:description', content: desc }],
      ['meta', { name: 'twitter:image', content: image }],
    )
    return head
  },

  locales: {
    root: {
      label: 'English',
      lang: 'en',
      description: 'Guide to Local Eml, a free, open-source viewer and archive for .eml, .mbox and .pst mail that runs offline on Windows, macOS and Linux.',
      themeConfig: {
        nav: [
          { text: 'Home', link: site, target: '_self' },
          { text: 'Guide', link: '/', activeMatch: '^/(?!ko/|ja/|zh/).+' },
          { text: 'Try in browser', items: [{ text: 'Demo (resets when closed)', link: `${site}demo/` }, { text: 'Web version (beta, keeps your mail)', link: `${site}app/` }] },
          { text: 'Releases', link: `${repo}/releases` },
        ],
        sidebar: groups.en,
        editLink: { pattern: `${repo}/edit/main/docs/site/:path`, text: 'Edit this page on GitHub' },
        outline: { label: 'On this page' },
        docFooter: { prev: 'Previous', next: 'Next' },
      },
    },
    ko: {
      label: '한국어',
      lang: 'ko',
      link: '/ko/',
      description: 'Local Eml 사용 설명서. 흩어진 .eml, .mbox, .pst 메일을 내 컴퓨터 한 곳에 모아, 인터넷 없이 검색하고 열어볼 수 있는 무료 오픈소스 메일 보관함입니다.',
      themeConfig: {
        nav: [
          { text: '홈', link: `${site}ko/`, target: '_self' },
          { text: '가이드', link: '/ko/', activeMatch: '^/ko/.+' },
          { text: '브라우저에서 쓰기', items: [{ text: '데모 (닫으면 초기화)', link: `${site}demo/` }, { text: '웹 버전 (베타, 메일 보관)', link: `${site}app/` }] },
          { text: '릴리스', link: `${repo}/releases` },
        ],
        sidebar: groups.ko,
        editLink: { pattern: `${repo}/edit/main/docs/site/:path`, text: 'GitHub에서 이 페이지 수정' },
        outline: { label: '이 페이지에서' },
        docFooter: { prev: '이전', next: '다음' },
        darkModeSwitchLabel: '테마',
        sidebarMenuLabel: '메뉴',
        returnToTopLabel: '맨 위로',
        langMenuLabel: '언어',
      },
    },
    ja: {
      label: '日本語',
      lang: 'ja',
      link: '/ja/',
      description: 'Local Emlの使い方ガイド。散らばった.eml、.mbox、.pstのメールを自分のPCの一か所にまとめ、インターネットなしで検索して開ける無料・オープンソースのメール保管庫です。',
      themeConfig: {
        nav: [
          { text: 'ホーム', link: `${site}ja/`, target: '_self' },
          { text: 'ガイド', link: '/ja/', activeMatch: '^/ja/.+' },
          { text: 'ブラウザで使う', items: [{ text: 'デモ（閉じるとリセット）', link: `${site}demo/` }, { text: 'Web版（ベータ、メールを保存）', link: `${site}app/` }] },
          { text: 'リリース', link: `${repo}/releases` },
        ],
        sidebar: groups.ja,
        editLink: { pattern: `${repo}/edit/main/docs/site/:path`, text: 'GitHubでこのページを編集' },
        outline: { label: 'このページの内容' },
        docFooter: { prev: '前へ', next: '次へ' },
        darkModeSwitchLabel: 'テーマ',
        sidebarMenuLabel: 'メニュー',
        returnToTopLabel: 'トップに戻る',
        langMenuLabel: '言語',
      },
    },
    // Simplified Chinese. The path is /zh/; a Traditional edition would sit
    // beside it as /zh-tw/.
    zh: {
      label: '简体中文',
      lang: 'zh-CN',
      link: '/zh/',
      description: 'Local Eml 使用指南。把分散的 .eml、.mbox、.pst 邮件集中到自己电脑上的一个地方，无需联网即可搜索和打开的免费开源邮件存档工具。',
      themeConfig: {
        nav: [
          { text: '首页', link: `${site}zh/`, target: '_self' },
          { text: '指南', link: '/zh/', activeMatch: '^/zh/.+' },
          { text: '在浏览器中使用', items: [{ text: '演示（关闭后重置）', link: `${site}demo/` }, { text: '网页版（测试版，保留邮件）', link: `${site}app/` }] },
          { text: '版本发布', link: `${repo}/releases` },
        ],
        sidebar: groups.zh,
        editLink: { pattern: `${repo}/edit/main/docs/site/:path`, text: '在 GitHub 上编辑此页' },
        outline: { label: '本页内容' },
        docFooter: { prev: '上一页', next: '下一页' },
        darkModeSwitchLabel: '主题',
        sidebarMenuLabel: '菜单',
        returnToTopLabel: '回到顶部',
        langMenuLabel: '语言',
      },
    },
  },

  themeConfig: {
    logo: '/icon.png',
    socialLinks: [{ icon: 'github', link: repo }],
    search: {
      provider: 'local',
      options: {
        locales: {
          ko: {
            translations: {
              button: { buttonText: '검색', buttonAriaLabel: '검색' },
              modal: {
                noResultsText: '결과가 없습니다',
                resetButtonTitle: '지우기',
                displayDetails: '자세히 보기',
                footer: { selectText: '선택', navigateText: '이동', closeText: '닫기' },
              },
            },
          },
          ja: {
            translations: {
              button: { buttonText: '検索', buttonAriaLabel: '検索' },
              modal: {
                noResultsText: '結果が見つかりません',
                resetButtonTitle: 'クリア',
                displayDetails: '詳細を表示',
                footer: { selectText: '選択', navigateText: '移動', closeText: '閉じる' },
              },
            },
          },
          zh: {
            translations: {
              button: { buttonText: '搜索', buttonAriaLabel: '搜索' },
              modal: {
                noResultsText: '没有找到结果',
                resetButtonTitle: '清除',
                displayDetails: '显示详情',
                footer: { selectText: '选择', navigateText: '切换', closeText: '关闭' },
              },
            },
          },
        },
      },
    },
  },
})
