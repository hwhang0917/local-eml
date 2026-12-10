import { defineConfig } from 'vitepress'

const repo = 'https://github.com/hwhang0917/local-eml'
// The landing page (docs/intro) is served at the site root; the docs live
// under /docs/ beside it. Screenshots are referenced from the landing page
// so they exist once.
const site = 'https://local-eml.runfridge.dev/'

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
}

const pages = {
  en: [
    { text: 'Install', link: '/install' },
    { text: 'Importing mail', link: '/import' },
    { text: 'Searching', link: '/search' },
    { text: 'Browsing attachments', link: '/attachments' },
    { text: 'Contacts', link: '/contacts' },
    { text: 'Library stats', link: '/stats' },
    { text: 'Receiving new mail', link: '/sync' },
    { text: 'Spam & phishing', link: '/spam-phishing' },
    { text: 'AI agents (MCP)', link: '/ai-agents' },
    { text: 'Ask AI (local model)', link: '/local-ai' },
    { text: 'Privacy & your data', link: '/privacy' },
    { text: 'Network connections', link: '/network' },
    { text: 'Read-only by design', link: '/read-only' },
    { text: 'Settings & CLI', link: '/settings-cli' },
    { text: 'Troubleshooting', link: '/troubleshooting' },
    { text: 'FAQ', link: '/faq' },
  ],
  ko: [
    { text: '설치', link: '/ko/install' },
    { text: '메일 가져오기', link: '/ko/import' },
    { text: '검색', link: '/ko/search' },
    { text: '첨부파일 둘러보기', link: '/ko/attachments' },
    { text: '연락처', link: '/ko/contacts' },
    { text: '라이브러리 통계', link: '/ko/stats' },
    { text: '새 메일 받기', link: '/ko/sync' },
    { text: '스팸·피싱', link: '/ko/spam-phishing' },
    { text: 'AI 에이전트 (MCP)', link: '/ko/ai-agents' },
    { text: '로컬 AI에게 질문', link: '/ko/local-ai' },
    { text: '개인정보와 데이터', link: '/ko/privacy' },
    { text: '네트워크 연결', link: '/ko/network' },
    { text: '설계부터 읽기 전용', link: '/ko/read-only' },
    { text: '설정과 CLI', link: '/ko/settings-cli' },
    { text: '문제 해결', link: '/ko/troubleshooting' },
    { text: '자주 묻는 질문', link: '/ko/faq' },
  ],
  ja: [
    { text: 'インストール', link: '/ja/install' },
    { text: 'メールのインポート', link: '/ja/import' },
    { text: '検索', link: '/ja/search' },
    { text: '添付ファイルを探す', link: '/ja/attachments' },
    { text: '連絡先', link: '/ja/contacts' },
    { text: 'ライブラリの統計', link: '/ja/stats' },
    { text: '新着メールの受信', link: '/ja/sync' },
    { text: '迷惑メール・フィッシング', link: '/ja/spam-phishing' },
    { text: 'AIエージェント（MCP）', link: '/ja/ai-agents' },
    { text: 'ローカルAIに質問', link: '/ja/local-ai' },
    { text: 'プライバシーとデータ', link: '/ja/privacy' },
    { text: 'ネットワーク接続', link: '/ja/network' },
    { text: '設計から読み取り専用', link: '/ja/read-only' },
    { text: '設定とCLI', link: '/ja/settings-cli' },
    { text: 'トラブルシューティング', link: '/ja/troubleshooting' },
    { text: 'よくある質問', link: '/ja/faq' },
  ],
}

export default defineConfig({
  base: '/docs/',
  title: 'Local Eml',
  cleanUrls: true,
  // The app's own address is a link worth keeping even though no public
  // checker can resolve it.
  ignoreDeadLinks: [/^http:\/\/localhost/],
  head: [['link', { rel: 'icon', href: '/docs/icon.png' }]],

  locales: {
    root: {
      label: 'English',
      lang: 'en',
      description: 'A private, local viewer and archive for .eml files.',
      themeConfig: {
        nav: [
          { text: 'Home', link: site },
          { text: 'Guide', link: '/install' },
          { text: 'Try in browser', items: [{ text: 'Demo (resets when closed)', link: `${site}demo/` }, { text: 'Web version (beta, keeps your mail)', link: `${site}app/` }] },
          { text: 'Releases', link: `${repo}/releases` },
        ],
        sidebar: [{ text: 'How-to', items: howto.en }, { text: 'Guide', items: pages.en }],
        editLink: { pattern: `${repo}/edit/main/docs/site/:path`, text: 'Edit this page on GitHub' },
        outline: { label: 'On this page' },
        docFooter: { prev: 'Previous', next: 'Next' },
      },
    },
    ko: {
      label: '한국어',
      lang: 'ko',
      link: '/ko/',
      description: '내 PC에서 .eml 파일을 보관하고 읽는 개인용 뷰어.',
      themeConfig: {
        nav: [
          { text: '홈', link: site },
          { text: '가이드', link: '/ko/install' },
          { text: '브라우저에서 쓰기', items: [{ text: '데모 (닫으면 초기화)', link: `${site}demo/` }, { text: '웹 버전 (베타, 메일 보관)', link: `${site}app/` }] },
          { text: '릴리스', link: `${repo}/releases` },
        ],
        sidebar: [{ text: '따라하기', items: howto.ko }, { text: '가이드', items: pages.ko }],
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
      description: '自分のPCで.emlファイルを保管して読むための、プライベートなビューア。',
      themeConfig: {
        nav: [
          { text: 'ホーム', link: site },
          { text: 'ガイド', link: '/ja/install' },
          { text: 'ブラウザで使う', items: [{ text: 'デモ（閉じるとリセット）', link: `${site}demo/` }, { text: 'Web版（ベータ、メールを保存）', link: `${site}app/` }] },
          { text: 'リリース', link: `${repo}/releases` },
        ],
        sidebar: [{ text: '手順ガイド', items: howto.ja }, { text: 'ガイド', items: pages.ja }],
        editLink: { pattern: `${repo}/edit/main/docs/site/:path`, text: 'GitHubでこのページを編集' },
        outline: { label: 'このページの内容' },
        docFooter: { prev: '前へ', next: '次へ' },
        darkModeSwitchLabel: 'テーマ',
        sidebarMenuLabel: 'メニュー',
        returnToTopLabel: 'トップに戻る',
        langMenuLabel: '言語',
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
        },
      },
    },
  },
})
