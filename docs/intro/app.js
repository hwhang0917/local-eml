/* Static landing page: language and theme switches, screenshot and install tabs, OS-aware download, copy buttons. */
;(() => {
  const REPO = 'https://github.com/hwhang0917/local-eml'
  const ASSET = (name) => `${REPO}/releases/latest/download/${name}`

  const I18N = {
    en: {
      'nav.install': 'Download',
      'nav.features': 'Features',
      'nav.docs': 'Docs',
      'hero.eyebrow': "Free, open-source EML and PST viewer",
      'hero.title': '<span class="line">Open and search old mail.</span><span class="line">No Outlook, no internet.</span>',
      'proof.cjk.t': "Search Korean, Chinese and Japanese by sound",
      'proof.cjk.c': "<code>ㅎㄱ</code> finds 한국, <code>bj</code> finds 北京, <code>tokyo</code> finds 東京.",
      'proof.ro.t': "Read-only by design",
      'proof.ro.c': 'It never changes your mailbox. A test on every build fails if an import tries to write. <a href="docs/read-only">How to check</a>',
      'proof.free.t': "Free and open source",
      'proof.free.c': "GPL-3.0. No account, no paid tier, no telemetry.",
      'hero.download': 'Download',
      'hero.demo': 'Try it in your browser',
      'hero.app': 'Web version (beta): keeps your mail in the browser',
      'hero.other': 'Other platforms',
      'hero.phone': 'Local Eml runs on a computer. Open this page there to download it.',
      'hero.badges': 'Windows · macOS · Linux · GPL-3.0',
      'screens.title': 'A quiet place to read',
      'screens.sub': 'Everything runs on 127.0.0.1 in your normal browser. It looks like an app, not a server.',
      'screens.library': 'Library',
      'screens.search': 'Search',
      'screens.viewer': 'Reading',
      'screens.stats': 'Stats',
      'screens.import': 'Import',
      'screens.attachments': 'Attachments',
      'screens.cap.attachments': 'Every file from every message in one table. Filter by type or sender, sort by size, and open the email it came in.',
      'screens.contacts': 'Contacts',
      'screens.cap.contacts': 'Everyone in your archive, most mail first. Star the people you look up often, or keep only the ones you wrote to yourself, then open a person to see your conversations and the files they sent.',
      'screens.folders': 'Folders',
      'screens.cap.folders': 'Optional folder view: accounts and folders on the left, the folder\'s mail in the middle, and the email beside it. Folders follow where the mail came from.',
      'screens.cap.library': 'Threads grouped by conversation, stars, colour categories and read tracking. Select several rows to mark or delete them together.',
      'screens.cap.search': 'Full-text search with highlighted matches and filters like <code>from:</code>, <code>has:attachment</code> and <code>after:</code>. Save a search for later, or export its results as a .zip, an .mbox or a PDF.',
      'screens.cap.viewer': 'HTML mail in a sandboxed frame with remote images blocked, the whole conversation one click away, and buttons to print or delete.',
      'screens.cap.stats': 'Mail over time, when it arrives, who sends the most and what takes up space. Handy for deciding what to keep.',
      'screens.cap.import': 'Drop files, folders or archives, or pull from S3 and IMAP. Saved accounts sit on cards, with a switch for background sync.',
      'install.title': 'Download and double-click',
      'install.sub':
        "No installer, no account. Download the file for your OS and open it; Local Eml appears in its own window. Close the window when you're done and nothing keeps running.",
      'install.win':
        `Download <a href="${ASSET('local-eml-windows-amd64.exe')}"><code>local-eml-windows-amd64.exe</code></a> and double-click it. The first time, Windows may show "Windows protected your PC" because the file is new to it: choose <strong>More info → Run anyway</strong>.`,
      'install.mac':
        `Download <a href="${ASSET('local-eml-darwin-arm64.app.zip')}"><code>local-eml-darwin-arm64.app.zip</code></a> (Apple silicon) or <a href="${ASSET('local-eml-darwin-amd64.app.zip')}"><code>local-eml-darwin-amd64.app.zip</code></a> (Intel), unzip it and double-click <strong>Local Eml</strong>. If macOS says it can't verify the developer, go to <strong>System Settings → Privacy &amp; Security</strong> and choose <strong>Open Anyway</strong>, then open it again.`,
      'install.linux': `Download <a href="${ASSET('local-eml-linux-amd64')}"><code>local-eml-linux-amd64</code></a>, mark it executable (<code>chmod +x</code>), and run it. It opens in your browser.`,
      'install.howto':
        'Step-by-step guides: <a href="docs/how-to/open-eml-files">open .eml files</a> · <a href="docs/how-to/takeout-mbox">import a Google Takeout .mbox</a> · <a href="docs/how-to/pst-without-outlook">open a .pst without Outlook</a> · <a href="docs/how-to/free-up-gmail">free up Gmail storage</a>',
      'install.svc.sub':
        'One line installs it as a background service that starts on boot and keeps fetching new IMAP mail. It downloads the latest release and verifies it first.',
      'install.copy': 'Copy',
      'install.agent.lead': "<strong>Or ask your AI agent.</strong> Paste this into Claude Code, Codex or another agent that can run commands. It asks whether you want the download, a package manager or the background service before it changes anything.",
      'install.agent.head': "Prompt for your agent",
      'install.agent.prompt': "Read https://local-eml.runfridge.dev/SKILL.md and install Local Eml on this machine.",
      'install.copied': 'Copied',
      'install.pkg.sub': 'It keeps Local Eml updated for you. Afterwards, run <code>local-eml install</code> once to start it in the background.',
      'install.pkg.deb': `Download from the <a href="${REPO}/releases/latest">release page</a>`,
      'features.title': 'What it does',
      'f.import.t': 'Import anything',
      'f.search.t': 'Search that speaks CJK',
      'f.private.t': 'Private by design',
      'f.safe.t': 'Tracker-free reading',
      'f.sync.t': 'Keeps up with new mail',
      'f.export.t': 'Yours to take with you',
      'f.attach.t': 'Every attachment in one place',
      'f.stats.t': 'See what you have',
      'f.tidy.t': 'Tidy up and print',
      'f.people.t': 'Everyone you\'ve written to',
      'f.agents.t': 'Ask an AI agent, if you want',
      'f.layout.t': 'List or folders, light or dark',
      'not.t': "What it isn't:",
      'not.b':
        "a mail client. You can't compose, send or reply. Keep your usual client for daily mail; use Local Eml for the mail you want to keep but not carry.",
      "nav.theme.dark": "Switch to dark theme",
      "nav.theme.light": "Switch to light theme",
      "nav.lang": "Language",
      "hero.lead": "Outlook <code>.pst</code> files, Gmail Takeout exports, <code>.mbox</code> and folders of <code>.eml</code> become one archive on your own computer that you can search. One file to run, no account, and your mail never leaves your machine.",
      "features.sub": "Everything an archive needs. No account, no telemetry. On its own, it only checks GitHub for updates, and you can turn that off.",
      "f.import.c": "Files, folders, Google Takeout, Thunderbird, Outlook, IMAP or S3. Duplicates are skipped.",
      "f.search.c": "Korean by initial consonants, Chinese by pinyin, Japanese by reading.",
      "f.private.c": "Listens only on your own computer. Saved passwords stay encrypted.",
      "f.safe.c": "Read old mail without telling anyone. Trackers stay silent, even in emails from years ago.",
      "f.sync.c": "Background IMAP sync in seconds. Your mailbox is never changed.",
      "f.attach.c": "One table of every file, previewed in the app: Hangul (HWP), Word, Excel, code, Markdown, even what's inside a zip.",
      "f.stats.c": "Mail over time, busy hours, top senders, what takes up space.",
      "f.tidy.c": "Colour categories, bulk actions, print or PDF, merge duplicates.",
      "f.people.c": "A page per person: conversations, files, and when you talked.",
      "f.export.c": "Export it all or one search. Automatic backups to a folder.",
      "f.agents.c": "MCP agents can search for you, read-only, with secrets masked.",
      "f.layout.c": "One list of everything, or accounts and folders beside a reading pane. Light, dark, or follow your computer.",
      "v.account": "account",
      "v.telemetry": "telemetry",
      "v.cloud": "cloud",
      "v.blocked": "Remote images blocked",
      "v.newmail": "New mail",
      "v.newmail.from": "Skyline Air · Your flight is confirmed",
      "v.newmail.from2": "Jamie Park · Lunch Thursday?",
      "v.cat.travel": "Travel",
      "v.cat.work": "Work",
      "v.cat.family": "Family",
      "v.folder": "Folder",
      "v.daily": "Every day",
      "v.ask": "Find last month's flight receipt",
      "v.answer": "Found it.",
      "v.trip": "Nov 14 · Seoul → Osaka",
      "v.amount": "$286",
      "install.tab.dl": "Download",
      "install.tab.pkg": "Package manager",
      "install.tab.svc": "Background service",
      'foot.contrib': 'Contributing',
      'foot.releases': 'Releases',
      os: { windows: 'for Windows', mac: 'for macOS (Apple silicon)', linux: 'for Linux (x86-64)' },
      title: "Local Eml — open and search old .pst, Gmail and .eml mail without Outlook",
      ogTitle: "Local Eml — open and search old mail without Outlook, offline",
      desc: "Open and search old Outlook .pst, Gmail Takeout, .mbox and .eml mail without Outlook, fully offline. Free and open source, read-only, with Korean 초성, Chinese pinyin and Japanese reading search. For Windows, macOS and Linux.",
    },
    ko: {
      'nav.install': '다운로드',
      'nav.features': '기능',
      'nav.docs': '문서',
      'hero.eyebrow': "무료 오픈소스 EML·PST 뷰어",
      'hero.title': '<span class="line">아웃룩도 인터넷도 없이</span><span class="line">지난 메일을 찾아보세요.</span>',
      'proof.cjk.t': "초성으로도 찾는 검색",
      'proof.cjk.c': "<code>ㅎㄱ</code>만 쳐도 한국이 나옵니다. 중국어는 병음, 일본어는 읽는 법으로도 찾습니다.",
      'proof.ro.t': "메일함은 그대로",
      'proof.ro.c': '읽기만 하고 메일함은 절대 바꾸지 않습니다. 쓰기를 시도하면 빌드마다 도는 테스트가 실패합니다. <a href="docs/ko/read-only">확인하는 방법</a>',
      'proof.free.t': "무료, 오픈소스",
      'proof.free.c': "GPL-3.0. 계정도, 유료 요금제도, 사용 기록 수집도 없습니다.",
      'hero.download': '다운로드',
      'hero.demo': '브라우저에서 체험하기',
      'hero.app': '웹 버전(베타): 메일을 브라우저에 보관',
      'hero.other': '다른 플랫폼',
      'hero.phone': 'Local Eml은 컴퓨터에서 실행됩니다. 컴퓨터에서 이 페이지를 열어 내려받으세요.',
      'hero.badges': 'Windows · macOS · Linux · GPL-3.0',
      'screens.title': '추적 걱정 없이 읽기',
      'screens.sub': '평소 쓰는 브라우저에서 열리지만, 모든 것이 내 컴퓨터(127.0.0.1) 안에서만 돌아갑니다. 서버가 아니라 앱처럼 쓸 수 있게 만들었습니다.',
      'screens.library': '라이브러리',
      'screens.search': '검색',
      'screens.viewer': '읽기',
      'screens.stats': '통계',
      'screens.import': '가져오기',
      'screens.attachments': '첨부파일',
      'screens.cap.attachments': '모든 메일의 첨부파일을 한 표에. 종류나 보낸 사람으로 거르고, 크기순으로 정렬하고, 붙어 온 메일을 바로 엽니다.',
      'screens.contacts': '연락처',
      'screens.cap.contacts': '보관함의 모든 사람을 메일을 많이 주고받은 순서로. 자주 찾는 사람은 별표하고 내가 메일을 보낸 사람만 골라 볼 수도 있습니다. 사람을 누르면 대화와 보내온 파일이 나옵니다.',
      'screens.folders': '폴더',
      'screens.cap.folders': '원하면 폴더 보기로: 왼쪽에 계정과 폴더, 가운데에 폴더의 메일, 옆에 열린 메일. 폴더는 메일을 가져온 곳을 그대로 따릅니다.',
      'screens.cap.library': '대화별 묶기, 별표, 색상 분류, 읽음 표시까지 한 화면에. 여러 줄을 골라 한꺼번에 표시하거나 지울 수 있습니다.',
      'screens.cap.search': '본문까지 찾고 찾은 단어는 강조해서 보여 줍니다. <code>from:</code>, <code>has:attachment</code>, <code>after:</code> 같은 필터도 쓸 수 있고, 초성이나 중국어 병음, 일본어 읽는 법으로도 찾아냅니다. 검색은 저장해 두거나 결과만 .zip, .mbox, PDF로 내보낼 수 있습니다.',
      'screens.cap.viewer': 'HTML 메일은 격리된 영역에서, 외부 이미지는 막힌 채로. 대화 전체가 클릭 한 번이면 열리고, 인쇄와 삭제도 바로 할 수 있습니다.',
      'screens.cap.stats': '기간별 메일 수, 메일이 오는 시간대, 많이 보낸 사람, 용량을 차지하는 것까지. 무엇을 남길지 정할 때 유용합니다.',
      'screens.cap.import': '파일·폴더·압축 파일을 끌어다 놓거나 S3와 IMAP에서 바로 가져옵니다. 저장한 계정은 카드로 모여 있고, 스위치 하나로 백그라운드 동기화를 켭니다.',
      'install.title': '다운로드 후 바로 실행',
      'install.sub': '설치 프로그램도 계정도 없습니다. 내 운영체제에 맞는 파일을 내려받아 열면 Local Eml이 전용 창으로 나타납니다. 다 보고 창을 닫으면 그걸로 끝, 뒤에서 돌아가는 건 없습니다.',
      'install.win':
        `<a href="${ASSET('local-eml-windows-amd64.exe')}"><code>local-eml-windows-amd64.exe</code></a>를 내려받아 더블클릭하세요. 처음 한 번은 아직 알려지지 않은 파일이라 "Windows의 PC 보호" 창이 뜰 수 있습니다. <strong>추가 정보 → 실행</strong>을 선택하세요.`,
      'install.mac':
        `<a href="${ASSET('local-eml-darwin-arm64.app.zip')}"><code>local-eml-darwin-arm64.app.zip</code></a>(Apple silicon) 또는 <a href="${ASSET('local-eml-darwin-amd64.app.zip')}"><code>local-eml-darwin-amd64.app.zip</code></a>(Intel)를 내려받아 압축을 풀고 <strong>Local Eml</strong>을 더블클릭하세요. 개발자를 확인할 수 없다고 나오면 <strong>시스템 설정 → 개인정보 보호 및 보안</strong>에서 <strong>그래도 열기</strong>를 누른 뒤 다시 여세요.`,
      'install.linux': `<a href="${ASSET('local-eml-linux-amd64')}"><code>local-eml-linux-amd64</code></a>를 내려받아 실행 권한을 주고(<code>chmod +x</code>) 실행하세요. 브라우저에서 열립니다.`,
      'install.howto':
        '따라하기: <a href="docs/ko/how-to/open-eml-files">.eml 파일 열기</a> · <a href="docs/ko/how-to/takeout-mbox">Google 테이크아웃 .mbox 가져오기</a> · <a href="docs/ko/how-to/pst-without-outlook">Outlook 없이 .pst 열기</a> · <a href="docs/ko/how-to/free-up-gmail">Gmail 용량 확보하기</a>',
      'install.svc.sub': '한 줄이면 부팅 시 자동으로 시작되고 새 IMAP 메일을 계속 받아오는 백그라운드 서비스로 설치됩니다. 최신 릴리스를 내려받아 무결성을 먼저 확인합니다.',
      'install.copy': '복사',
      'install.agent.lead': "<strong>AI 에이전트에게 맡겨도 됩니다.</strong> Claude Code, Codex처럼 명령을 실행할 수 있는 에이전트에 아래 문장을 붙여 넣으세요. 무엇이든 바꾸기 전에 내려받기, 패키지 관리자, 백그라운드 서비스 중 어떤 방법을 원하는지 먼저 물어봅니다.",
      'install.agent.head': "에이전트에게 보낼 문장",
      'install.agent.prompt': "https://local-eml.runfridge.dev/SKILL.md 를 읽고 이 컴퓨터에 Local Eml을 설치해 줘.",
      'install.copied': '복사됨',
      'install.pkg.sub': '업데이트는 패키지 관리자가 알아서 해 줍니다. 설치한 뒤 <code>local-eml install</code>을 한 번 실행하면 백그라운드에서 돌아갑니다.',
      'install.pkg.deb': `<a href="${REPO}/releases/latest">릴리스 페이지</a>에서 내려받기`,
      'features.title': '주요 기능',
      'f.import.t': '무엇이든 가져오기',
      'f.search.t': '한중일에 강한 검색',
      'f.private.t': '내 정보는 내 컴퓨터에만',
      'f.safe.t': '추적 없이 읽기',
      'f.sync.t': '새 메일도 놓치지 않게',
      'f.export.t': '언제든 들고 나갈 수 있게',
      'f.attach.t': '첨부파일을 한곳에서',
      'f.stats.t': '한눈에 보는 통계',
      'f.tidy.t': '정리하고 인쇄하기',
      'f.people.t': '주고받은 사람별로',
      'f.agents.t': '원하면 AI 에이전트에게',
      'f.layout.t': '목록이나 폴더로, 라이트나 다크로',
      'not.t': '이런 앱은 아니에요:',
      'not.b': '메일 클라이언트가 아닙니다. 쓰기·보내기·답장은 할 수 없어요. 평소 메일은 쓰던 클라이언트에서, 오래 남길 메일만 Local Eml에 보관하세요.',
      "nav.theme.dark": "다크 테마로 바꾸기",
      "nav.theme.light": "라이트 테마로 바꾸기",
      "nav.lang": "언어",
      "hero.lead": "Outlook <code>.pst</code>, Gmail 테이크아웃, <code>.mbox</code>, <code>.eml</code> 폴더를 내 컴퓨터 한 곳에 모아 검색할 수 있습니다. 파일 하나만 실행하면 되고, 계정도 필요 없고, 메일은 내 컴퓨터 밖으로 나가지 않습니다.",
      "features.sub": "보관함에 필요한 건 다 있습니다. 계정도 사용 정보 수집도 없습니다. 알아서 하는 연결은 GitHub 업데이트 확인뿐이고, 이것도 끌 수 있습니다.",
      "f.import.c": "파일, 폴더, Google 테이크아웃, Thunderbird, Outlook, IMAP, S3까지. 중복은 건너뜁니다.",
      "f.search.c": "한국어는 초성으로, 중국어는 병음으로, 일본어는 읽는 법으로.",
      "f.private.c": "내 컴퓨터에서 오는 접속만 받습니다. 저장한 비밀번호는 암호화됩니다.",
      "f.safe.c": "옛 메일을 읽어도 아무도 모릅니다. 몇 년 전 메일 속 추적기도 조용합니다.",
      "f.sync.c": "백그라운드 IMAP 동기화로 몇 초 안에. 메일함은 절대 건드리지 않습니다.",
      "f.attach.c": "모든 첨부파일을 한 표에. 한글(HWP)·워드·엑셀·코드·Markdown, zip 안까지 앱에서 바로 봅니다.",
      "f.stats.c": "기간별 메일 수, 바쁜 시간대, 많이 보낸 사람, 용량 차지하는 것.",
      "f.tidy.c": "색깔 분류, 한꺼번에 처리, 인쇄와 PDF, 중복 합치기.",
      "f.people.c": "사람마다 한 페이지: 대화, 파일, 연락한 시기.",
      "f.export.c": "전체나 검색 결과만 내보내기. 폴더로 자동 백업.",
      "f.agents.c": "MCP 에이전트가 대신 검색. 읽기 전용이고 비밀 정보는 가립니다.",
      "f.layout.c": "한 목록으로, 또는 계정·폴더 옆에 읽기 창을 두고. 라이트, 다크, 또는 컴퓨터 설정대로.",
      "v.account": "계정",
      "v.telemetry": "사용 기록 수집",
      "v.cloud": "클라우드",
      "v.blocked": "외부 이미지 차단됨",
      "v.newmail": "새 메일",
      "v.newmail.from": "Skyline Air · 항공권이 확정되었습니다",
      "v.newmail.from2": "박지민 · 목요일 점심 어때요?",
      "v.cat.travel": "여행",
      "v.cat.work": "업무",
      "v.cat.family": "가족",
      "v.folder": "폴더",
      "v.daily": "매일",
      "v.ask": "지난달 항공권 영수증 찾아 줘",
      "v.answer": "찾았어요.",
      "v.trip": "11월 14일 · 서울 → 오사카",
      "v.amount": "386,000원",
      "install.tab.dl": "내려받기",
      "install.tab.pkg": "패키지 관리자",
      "install.tab.svc": "백그라운드 서비스",
      'foot.contrib': '기여하기',
      'foot.releases': '릴리스',
      os: { windows: 'Windows용', mac: 'macOS용 (Apple 실리콘)', linux: 'Linux용 (x86-64)' },
      title: "Local Eml — 아웃룩 없이 지난 .pst, Gmail, .eml 메일 열고 검색하기",
      ogTitle: "Local Eml — 아웃룩도 인터넷도 없이 지난 메일 찾기",
      desc: "Outlook .pst, Gmail 테이크아웃, .mbox, .eml 메일을 아웃룩 없이, 인터넷 없이 열고 검색하세요. 초성 검색을 지원하고, 메일함은 읽기만 하는 무료 오픈소스 프로그램입니다. Windows, macOS, Linux에서 쓸 수 있습니다.",
    },
    ja: {
      'nav.install': 'ダウンロード',
      'nav.features': '機能',
      'nav.docs': 'ドキュメント',
      'hero.eyebrow': "無料・オープンソースのEML・PSTビューア",
      'hero.title': '<span class="line">Outlookなしで、</span><span class="line">古いメールを開いて検索。</span>',
      'proof.cjk.t': "読みで探せる検索",
      'proof.cjk.c': "<code>tokyo</code>で東京が見つかります。中国語はピンイン、韓国語は初声でも探せます。",
      'proof.ro.t': "読み取り専用の設計",
      'proof.ro.c': 'メールボックスは一切変更しません。書き込もうとすると、ビルドのたびに走るテストが失敗します。<a href="docs/ja/read-only">確かめ方</a>',
      'proof.free.t': "無料・オープンソース",
      'proof.free.c': "GPL-3.0。アカウントも有料プランもテレメトリもありません。",
      'hero.download': 'ダウンロード',
      'hero.demo': 'ブラウザで試す',
      'hero.app': 'Web版（ベータ）：メールをブラウザに保存',
      'hero.other': 'ほかのプラットフォーム',
      'hero.phone': 'Local Emlはパソコンで動きます。パソコンでこのページを開いてダウンロードしてください。',
      'hero.badges': 'Windows · macOS · Linux · GPL-3.0',
      'screens.title': '落ち着いて読める場所',
      'screens.sub': '普段お使いのブラウザで開きますが、すべて自分のコンピューター（127.0.0.1）の中だけで動きます。サーバーではなく、アプリとして使えるように作りました。',
      'screens.library': 'ライブラリ',
      'screens.search': '検索',
      'screens.viewer': '閲覧',
      'screens.stats': '統計',
      'screens.import': 'インポート',
      'screens.attachments': '添付ファイル',
      'screens.cap.attachments': 'すべてのメールの添付ファイルを1つの表に。種類や差出人で絞り込み、サイズ順に並べ、添付されていたメールをすぐに開けます。',
      'screens.contacts': '連絡先',
      'screens.cap.contacts': 'アーカイブにいるすべての人を、やり取りの多い順に。よく探す人にはスターを付け、自分が送った人だけに絞ることもできます。人を開くと、会話と送られてきたファイルが表示されます。',
      'screens.folders': 'フォルダー',
      'screens.cap.folders': 'お好みでフォルダー表示に。左にアカウントとフォルダー、中央にフォルダーのメール、その横にメール。フォルダーはメールの取り込み元をそのまま反映します。',
      'screens.cap.library': 'スレッドごとのまとめ表示、スター、色分けカテゴリ、既読管理。複数の行を選んで、まとめて既読にしたり削除したりできます。',
      'screens.cap.search': '本文まで探し、一致した箇所をハイライト。<code>from:</code>、<code>has:attachment</code>、<code>after:</code>などのフィルターも使えます。検索は保存でき、結果だけを.zip、.mbox、PDFとしてエクスポートすることもできます。',
      'screens.cap.viewer': 'HTMLメールは制限をかけた領域に表示し、外部画像はブロック。スレッド全体はワンクリックで開け、印刷や削除のボタンもあります。',
      'screens.cap.stats': 'メール数の推移、届く時間帯、多く送ってくる差出人、容量の内訳。何を残すか決めるときに役立ちます。',
      'screens.cap.import': 'ファイル、フォルダ、アーカイブをドラッグするか、S3やIMAPから取り込みます。保存したアカウントはカードに並び、スイッチ1つでバックグラウンド同期をオンにできます。',
      'install.title': 'ダウンロードしてダブルクリック',
      'install.sub':
        'インストーラーもアカウントも不要です。お使いのOS用のファイルをダウンロードして開くと、Local Emlが専用のウィンドウで起動します。使い終わってウィンドウを閉じれば、裏で動き続けるものはありません。',
      'install.win':
        `<a href="${ASSET('local-eml-windows-amd64.exe')}"><code>local-eml-windows-amd64.exe</code></a>をダウンロードしてダブルクリックします。初回は、まだ広く知られていないファイルのため「Windows によって PC が保護されました」と表示されることがあります。<strong>詳細情報 → 実行</strong>を選んでください。`,
      'install.mac':
        `<a href="${ASSET('local-eml-darwin-arm64.app.zip')}"><code>local-eml-darwin-arm64.app.zip</code></a>（Appleシリコン）または<a href="${ASSET('local-eml-darwin-amd64.app.zip')}"><code>local-eml-darwin-amd64.app.zip</code></a>（Intel）をダウンロードして展開し、<strong>Local Eml</strong>をダブルクリックします。開発元を確認できないと表示されたら、<strong>システム設定 → プライバシーとセキュリティ</strong>で<strong>このまま開く</strong>を選び、もう一度開いてください。`,
      'install.linux': `<a href="${ASSET('local-eml-linux-amd64')}"><code>local-eml-linux-amd64</code></a>をダウンロードし、実行権限を付けて（<code>chmod +x</code>）実行します。ブラウザで開きます。`,
      'install.howto':
        '手順ガイド：<a href="docs/ja/how-to/open-eml-files">.emlファイルを開く</a> · <a href="docs/ja/how-to/takeout-mbox">Google データエクスポートの.mboxを取り込む</a> · <a href="docs/ja/how-to/pst-without-outlook">Outlookなしで.pstを開く</a> · <a href="docs/ja/how-to/free-up-gmail">Gmailの容量を空ける</a>',
      'install.svc.sub':
        '1行のコマンドで、起動時に自動で立ち上がり、新着のIMAPメールを受信し続けるバックグラウンドサービスとしてインストールできます。最新リリースをダウンロードし、先に検証を行います。',
      'install.copy': 'コピー',
      'install.agent.lead': "<strong>AIエージェントに任せることもできます。</strong>Claude CodeやCodexなど、コマンドを実行できるエージェントに次の文を貼り付けてください。何かを変更する前に、ダウンロード、パッケージマネージャー、バックグラウンドサービスのどれを使うかを先に尋ねます。",
      'install.agent.head': "エージェントに送る文",
      'install.agent.prompt': "https://local-eml.runfridge.dev/SKILL.md を読んで、このコンピューターにLocal Emlをインストールして。",
      'install.copied': 'コピーしました',
      'install.pkg.sub': 'アップデートはパッケージマネージャーが行います。インストール後に<code>local-eml install</code>を一度実行すると、バックグラウンドで動きます。',
      'install.pkg.deb': `<a href="${REPO}/releases/latest">リリースページ</a>からダウンロード`,
      'features.title': 'できること',
      'f.import.t': '何でもインポート',
      'f.search.t': '日中韓に強い検索',
      'f.private.t': '情報は自分のコンピューターだけに',
      'f.safe.t': 'トラッキングなしで読む',
      'f.sync.t': '新着メールにも対応',
      'f.export.t': 'いつでも持ち出せる',
      'f.attach.t': '添付ファイルを一か所で',
      'f.stats.t': '全体を一目で',
      'f.tidy.t': '整理と印刷',
      'f.people.t': 'やり取りした人ごとに',
      'f.agents.t': '必要ならAIエージェントに',
      'f.layout.t': '一覧かフォルダー、ライトかダーク',
      'not.t': 'できないこと：',
      'not.b':
        'メールクライアントではありません。作成、送信、返信はできません。日々のメールはいつものクライアントで、手元に残しておきたいメールはLocal Emlで。',
      "nav.theme.dark": "ダークテーマに切り替え",
      "nav.theme.light": "ライトテーマに切り替え",
      "nav.lang": "言語",
      "hero.lead": "Outlookの<code>.pst</code>、GmailのTakeout、<code>.mbox</code>、<code>.eml</code>のフォルダを自分のPCの一か所にまとめて検索できます。インターネットは不要。実行するファイルは一つ、アカウントも不要で、メールがPCの外に出ることはありません。",
      "features.sub": "アーカイブに必要なものはすべて。アカウントも利用状況の送信もありません。自動で行う通信はGitHubへの更新確認だけで、それもオフにできます。",
      "f.import.c": "ファイル、フォルダ、Google データエクスポート、Thunderbird、Outlook、IMAP、S3。重複はスキップ。",
      "f.search.c": "日本語は読みで、中国語はピンインで、韓国語は初声で。",
      "f.private.c": "自分のコンピューターからの接続だけを受け付けます。保存したパスワードは暗号化。",
      "f.safe.c": "昔のメールを開いても、誰にも知られません。何年も前のメールのトラッカーも反応しません。",
      "f.sync.c": "バックグラウンドのIMAP同期で数秒以内に。メールボックスは変更しません。",
      "f.attach.c": "すべての添付ファイルを1つの表に。HWP、Word、Excel、コード、Markdown、ZIPの中身までアプリ内でプレビュー。",
      "f.stats.c": "メール数の推移、届く時間帯、上位の差出人、容量の内訳。",
      "f.tidy.c": "色分けカテゴリ、一括操作、印刷とPDF、重複の統合。",
      "f.people.c": "人ごとに1ページ：会話、ファイル、やり取りの時期。",
      "f.export.c": "全体や検索結果だけをエクスポート。フォルダへ自動バックアップ。",
      "f.agents.c": "MCPエージェントが代わりに検索。読み取り専用で、秘密は伏せます。",
      "f.layout.c": "1つの一覧で、またはアカウントとフォルダーの横に閲覧ウィンドウ。ライト、ダーク、またはパソコンの設定に合わせて。",
      "v.account": "アカウント",
      "v.telemetry": "利用状況の収集",
      "v.cloud": "クラウド",
      "v.blocked": "外部画像をブロック",
      "v.newmail": "新着メール",
      "v.newmail.from": "Skyline Air · フライトが確定しました",
      "v.newmail.from2": "田中 · 木曜のランチどう？",
      "v.cat.travel": "旅行",
      "v.cat.work": "仕事",
      "v.cat.family": "家族",
      "v.folder": "フォルダ",
      "v.daily": "毎日",
      "v.ask": "先月の航空券の領収書を探して",
      "v.answer": "ありました。",
      "v.trip": "11月14日 · ソウル → 大阪",
      "v.amount": "¥42,800",
      "install.tab.dl": "ダウンロード",
      "install.tab.pkg": "パッケージマネージャー",
      "install.tab.svc": "バックグラウンドサービス",
      'foot.contrib': 'コントリビュート',
      'foot.releases': 'リリース',
      os: { windows: 'Windows版', mac: 'macOS版（Appleシリコン）', linux: 'Linux版（x86-64）' },
      title: "Local Eml — Outlookなしで古い.pst・Gmail・.emlメールを開いて検索",
      ogTitle: "Local Eml — Outlookなしで、オフラインで古いメールを検索",
      desc: "Outlookの.pst、GmailのTakeout、.mbox、.emlのメールを、Outlookなしで、オフラインで開いて検索できます。読みでの検索に対応し、メールボックスは読み取るだけ。無料・オープンソースで、Windows・macOS・Linuxで使えます。",
    },
    // Simplified Chinese; the same code as the app's locale.
    'zh-CN': {
      'nav.install': '下载',
      'nav.features': '功能',
      'nav.docs': '文档',
      'hero.eyebrow': "免费、开源的 EML 和 PST 查看器",
      'hero.title': '<span class="line">无需 Outlook，无需联网，</span><span class="line">打开并搜索旧邮件。</span>',
      'proof.cjk.t': "拼音也能搜",
      'proof.cjk.c': "输入 <code>bj</code> 就能找到北京。日文可按读音、韩文可按初声查找。",
      'proof.ro.t': "只读设计",
      'proof.ro.c': '绝不修改你的邮箱。导入一旦尝试写入，每次构建都会运行的测试就会失败。<a href="docs/zh/read-only">如何验证</a>',
      'proof.free.t': "免费开源",
      'proof.free.c': "GPL-3.0。无需账号，没有付费版，不收集使用数据。",
      'hero.download': '下载',
      'hero.demo': '在浏览器中试用',
      'hero.app': '网页版（测试版）：邮件保存在浏览器中',
      'hero.other': '其他平台',
      'hero.phone': 'Local Eml 在电脑上运行。请在电脑上打开此页面下载。',
      'hero.badges': 'Windows · macOS · Linux · GPL-3.0',
      'screens.title': '一个安静的阅读之处',
      'screens.sub': '一切都在你常用的浏览器中运行，地址是 127.0.0.1。它用起来像一个应用，而不是服务器。',
      'screens.library': '邮件库',
      'screens.search': '搜索',
      'screens.viewer': '阅读',
      'screens.stats': '统计',
      'screens.import': '导入',
      'screens.attachments': '附件',
      'screens.cap.attachments': '所有邮件中的所有文件汇成一张表。按类型或发件人筛选，按大小排序，并打开附带该文件的邮件。',
      'screens.contacts': '联系人',
      'screens.cap.contacts': '归档中的每一个人，邮件最多的排在最前。给常查找的人加星标，或只保留你自己写过信的人，然后打开某个人，查看你们的会话和对方发来的文件。',
      'screens.folders': '文件夹',
      'screens.cap.folders': '可选的文件夹视图：左侧是账户和文件夹，中间是文件夹中的邮件，旁边是打开的邮件。文件夹与邮件的来源保持一致。',
      'screens.cap.library': '按会话分组、星标、颜色分类和已读跟踪。选中多行即可一起标记或删除。',
      'screens.cap.search': '全文搜索，匹配之处高亮显示，并支持 <code>from:</code>、<code>has:attachment</code>、<code>after:</code> 等筛选条件。可以保存搜索以便日后使用，或把结果导出为 .zip、.mbox 或 PDF。',
      'screens.cap.viewer': 'HTML 邮件显示在沙盒框架中，远程图片被屏蔽，整个会话一键可达，还有打印和删除按钮。',
      'screens.cap.stats': '邮件数量变化、到达时间、谁发得最多，以及什么占用了空间。在决定保留什么时很有用。',
      'screens.cap.import': '拖入文件、文件夹或归档，或从 S3 和 IMAP 拉取。已保存的账户以卡片显示，带有后台同步开关。',
      'install.title': '下载后双击即可',
      'install.sub':
        '没有安装程序，不需要账号。下载适合你系统的文件并打开，Local Eml 就会出现在自己的窗口中。用完后关闭窗口，不会有任何东西继续运行。',
      'install.win':
        `下载 <a href="${ASSET('local-eml-windows-amd64.exe')}"><code>local-eml-windows-amd64.exe</code></a> 并双击。第一次运行时，由于 Windows 还不认识这个文件，可能会显示“Windows 已保护你的电脑”：请选择<strong>更多信息 → 仍要运行</strong>。`,
      'install.mac':
        `下载 <a href="${ASSET('local-eml-darwin-arm64.app.zip')}"><code>local-eml-darwin-arm64.app.zip</code></a>（Apple 芯片）或 <a href="${ASSET('local-eml-darwin-amd64.app.zip')}"><code>local-eml-darwin-amd64.app.zip</code></a>（Intel），解压后双击 <strong>Local Eml</strong>。如果 macOS 提示无法验证开发者，请前往<strong>系统设置 → 隐私与安全性</strong>，选择<strong>仍要打开</strong>，然后再次打开它。`,
      'install.linux': `下载 <a href="${ASSET('local-eml-linux-amd64')}"><code>local-eml-linux-amd64</code></a>，赋予可执行权限（<code>chmod +x</code>），然后运行。它会在浏览器中打开。`,
      'install.howto':
        '操作指南：<a href="docs/zh/how-to/open-eml-files">打开 .eml 文件</a> · <a href="docs/zh/how-to/takeout-mbox">导入 Google 导出的 .mbox</a> · <a href="docs/zh/how-to/pst-without-outlook">不用 Outlook 打开 .pst</a> · <a href="docs/zh/how-to/free-up-gmail">释放 Gmail 存储空间</a>',
      'install.svc.sub':
        '一行命令即可把它安装为后台服务，开机自动启动，并持续收取新的 IMAP 邮件。它会下载最新版本并先进行校验。',
      'install.copy': '复制',
      'install.agent.lead': "<strong>也可以让 AI 智能体来安装。</strong>把下面这句话粘贴给 Claude Code、Codex 等能运行命令的智能体。在改动任何东西之前，它会先问你想用下载、包管理器还是后台服务。",
      'install.agent.head': "发给智能体的话",
      'install.agent.prompt': "阅读 https://local-eml.runfridge.dev/SKILL.md ，然后在这台电脑上安装 Local Eml。",
      'install.copied': '已复制',
      'install.pkg.sub': '包管理器会替你保持 Local Eml 为最新版本。安装后运行一次 <code>local-eml install</code>，即可让它在后台运行。',
      'install.pkg.deb': `从<a href="${REPO}/releases/latest">发布页面</a>下载`,
      'features.title': '它能做什么',
      'f.import.t': '什么都能导入',
      'f.search.t': '中日韩都能搜',
      'f.private.t': '从设计上保护隐私',
      'f.safe.t': '无追踪阅读',
      'f.sync.t': '新邮件也跟得上',
      'f.export.t': '随时可以带走',
      'f.attach.t': '所有附件，一处查看',
      'f.stats.t': '一眼看清全貌',
      'f.tidy.t': '整理与打印',
      'f.people.t': '每一位通信对象',
      'f.agents.t': '需要时，交给 AI 智能体',
      'f.layout.t': '列表或文件夹，浅色或深色',
      'not.t': '它不是什么：',
      'not.b':
        '它不是邮件客户端。不能撰写、发送或回复邮件。日常邮件请继续使用你习惯的客户端；想留存但不必随身带着的邮件，交给 Local Eml。',
      "nav.theme.dark": "切换到深色主题",
      "nav.theme.light": "切换到浅色主题",
      "nav.lang": "语言",
      "hero.lead": "把 Outlook <code>.pst</code>、Gmail Takeout 导出、<code>.mbox</code> 和整个文件夹的 <code>.eml</code> 集中到自己电脑上的一个存档里，随时搜索。只需运行一个文件，无需账号，邮件不会离开你的电脑。",
      "features.sub": "归档所需的一切都有。无需账号，不收集使用数据。它自己只会连接 GitHub 检查更新，而且可以关闭。",
      "f.import.c": "文件、文件夹、Google 导出、Thunderbird、Outlook、IMAP 或 S3。重复的邮件会被跳过。",
      "f.search.c": "中文按拼音，日文按读音，韩文按初声。",
      "f.private.c": "只在你自己的电脑上监听。保存的密码始终加密。",
      "f.safe.c": "读旧邮件，不惊动任何人。即使是多年前的邮件，追踪器也毫无反应。",
      "f.sync.c": "后台 IMAP 同步，几秒内到达。绝不改动你的邮箱。",
      "f.attach.c": "所有文件汇成一张表，并在应用内预览：HWP、Word、Excel、代码、Markdown，甚至 zip 里的内容。",
      "f.stats.c": "邮件数量变化、繁忙时段、主要发件人、空间占用。",
      "f.tidy.c": "颜色分类、批量操作、打印或 PDF、合并重复邮件。",
      "f.people.c": "每人一页：会话、文件，以及你们何时联系过。",
      "f.export.c": "导出全部或某次搜索的结果。自动备份到文件夹。",
      "f.agents.c": "MCP 智能体可以替你搜索，只读，并遮蔽机密信息。",
      "f.layout.c": "所有邮件一个列表，或账户和文件夹旁边配上阅读窗格。浅色、深色，或跟随电脑设置。",
      "v.account": "账号",
      "v.telemetry": "遥测",
      "v.cloud": "云端",
      "v.blocked": "已屏蔽远程图片",
      "v.newmail": "新邮件",
      "v.newmail.from": "Skyline Air · 您的航班已确认",
      "v.newmail.from2": "王伟 · 周四一起吃午饭？",
      "v.cat.travel": "旅行",
      "v.cat.work": "工作",
      "v.cat.family": "家人",
      "v.folder": "文件夹",
      "v.daily": "每天",
      "v.ask": "找一下上个月的机票收据",
      "v.answer": "找到了。",
      "v.trip": "11月14日 · 首尔 → 大阪",
      "v.amount": "2,060 元",
      "install.tab.dl": "下载",
      "install.tab.pkg": "包管理器",
      "install.tab.svc": "后台服务",
      "v.q": "bj",
      "v.hit1": "<mark>北京</mark>出差行程",
      "v.hit2": "<mark>北京</mark>分公司月度报告",
      'foot.contrib': '参与贡献',
      'foot.releases': '版本发布',
      os: { windows: 'Windows 版', mac: 'macOS 版（Apple 芯片）', linux: 'Linux 版（x86-64）' },
      title: "Local Eml — 无需 Outlook 打开并搜索旧的 .pst、Gmail 和 .eml 邮件",
      ogTitle: "Local Eml — 无需 Outlook、无需联网，搜索旧邮件",
      desc: "无需 Outlook、无需联网，打开并搜索旧的 Outlook .pst、Gmail Takeout、.mbox 和 .eml 邮件。支持拼音搜索，只读取不修改邮箱，免费开源，支持 Windows、macOS 和 Linux。",
    },
  }

  const LANGS = Object.keys(I18N)
  // Each language also has its own pre-rendered copy of this page (made by
  // scripts/build-intro.mjs at deploy time) so search engines can index it.
  // Those copies set data-lang and data-root="../" on <html>.
  const LANG_PATH = { en: '', ko: 'ko/', ja: 'ja/', 'zh-CN': 'zh/' }
  const DOCS_PATH = { en: 'docs/', ko: 'docs/ko/', ja: 'docs/ja/', 'zh-CN': 'docs/zh/' }
  const PAGE_LANG = document.documentElement.dataset.lang
  const ROOT = document.documentElement.dataset.root || ''
  // Relative links in translated text point from the site root; on a
  // language copy they need the root prefix.
  const RELATIVE = /^(?![a-z][a-z0-9+.-]*:|[#/?]|\.\.\/)/i
  function fixLinks(scope) {
    if (!ROOT) return
    $$('a[href]', scope).forEach((a) => {
      const h = a.getAttribute('href')
      if (RELATIVE.test(h)) a.setAttribute('href', ROOT + h)
    })
  }
  // Locales without their own screenshots borrow another locale's.
  const SHOT_LANG = {}

  const $ = (s, r = document) => r.querySelector(s)
  const $$ = (s, r = document) => Array.from(r.querySelectorAll(s))
  const prefersDark = matchMedia('(prefers-color-scheme: dark)')

  // Theme: follows the system until the visitor picks one. Shares VitePress's
  // storage key and values ('auto' | 'light' | 'dark') so /docs/ matches.
  // The inline script in <head> applies it before first paint.
  const THEME_KEY = 'vitepress-theme-appearance'
  function storedTheme() {
    try {
      return localStorage.getItem(THEME_KEY) || 'auto'
    } catch {
      return 'auto'
    }
  }
  function isDark() {
    const a = storedTheme()
    return a === 'dark' || (a !== 'light' && prefersDark.matches)
  }
  function applyTheme() {
    document.documentElement.classList.toggle('dark', isDark())
  }

  function detectLang() {
    // Every Chinese tag (zh, zh-CN, zh-TW, zh-Hans) gets Simplified for now.
    if (LANGS.includes(PAGE_LANG)) return PAGE_LANG
    const norm = (l) => (/^zh\b/i.test(l || '') ? 'zh-CN' : l)
    const q = norm(new URLSearchParams(location.search).get('lang'))
    if (LANGS.includes(q)) return q
    try {
      const s = localStorage.getItem('intro-lang')
      if (LANGS.includes(s)) return s
    } catch {}
    const browser = norm(navigator.language)?.split('-')[0].toLowerCase()
    return LANGS.includes(norm(browser)) ? norm(browser) : 'en'
  }

  let lang = detectLang()
  let shot = 'viewer' // the hero already shows the library

  function shotSrc(name, dark) {
    return `${ROOT}img/${SHOT_LANG[lang] || lang}${dark ? '-dark' : ''}/${name}.webp`
  }

  function render() {
    const t = I18N[lang]
    document.documentElement.lang = lang
    document.title = t.title
    $('meta[name=description]')?.setAttribute('content', t.desc)
    $$('[data-i18n]').forEach((el) => {
      const v = t[el.dataset.i18n]
      if (v !== undefined) {
        el.innerHTML = v
        fixLinks(el)
      }
    })
    $('#nav-docs').href = ROOT + DOCS_PATH[lang]
    $('#lang-select').value = lang
    $('#lang-select').setAttribute('aria-label', t['nav.lang'])
    const tt = $('#theme-toggle')
    tt.setAttribute('aria-label', t[isDark() ? 'nav.theme.light' : 'nav.theme.dark'])
    tt.title = tt.getAttribute('aria-label')
    // The demo and web-version pages pick up the language from their links.
    for (const page of ['demo/', 'app/']) {
      $$(`a[href^="${ROOT}${page}"]`).forEach((el) => (el.href = ROOT + (lang === 'en' ? page : `${page}?lang=${lang}`)))
    }
    $('#hero-img').src = shotSrc('library', isDark())
    $('#hero-img').alt = t['screens.cap.library'].replace(/<[^>]+>/g, '')
    $('#dl-os').textContent = t.os[detectOS().key] || ''
    renderShot()
  }

  function renderShot() {
    const t = I18N[lang]
    $$('#shot-tabs button').forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.shot === shot)))
    $('#shot-img').src = shotSrc(shot, false)
    $('#shot-caption').innerHTML = t[`screens.cap.${shot}`]
    $('#shot-img').alt = t[`screens.cap.${shot}`].replace(/<[^>]+>/g, '')
  }

  function detectOS() {
    const ua = navigator.userAgent
    // Phones and tablets can't run it (iOS says "like Mac OS X"); offer no OS there.
    if (/iPhone|iPad|iPod|Android/i.test(ua)) return { key: '', asset: '' }
    if (/Windows/i.test(ua)) return { key: 'windows', asset: 'local-eml-windows-amd64.exe' }
    if (/Mac OS X|Macintosh/i.test(ua)) return { key: 'mac', asset: 'local-eml-darwin-arm64.app.zip' }
    if (/Linux/i.test(ua)) return { key: 'linux', asset: 'local-eml-linux-amd64' }
    return { key: '', asset: '' }
  }

  $('#lang-select').addEventListener('change', (e) => {
    lang = e.target.value
    try {
      localStorage.setItem('intro-lang', lang)
    } catch {}
    // Go to that language's own page, so the address can be shared.
    location.href = (ROOT + LANG_PATH[lang] || './') + location.hash
  })
  $('#theme-toggle').addEventListener('click', () => {
    const dark = !isDark()
    // Picking what the system already shows means "follow the system" again.
    const value = dark === prefersDark.matches ? 'auto' : dark ? 'dark' : 'light'
    try {
      localStorage.setItem(THEME_KEY, value)
    } catch {}
    applyTheme()
    render()
  })
  $$('#install-tabs button').forEach((b) =>
    b.addEventListener('click', () => {
      $$('#install-tabs button').forEach((x) => x.setAttribute('aria-pressed', String(x === b)))
      $$('#install .pane').forEach((p) => (p.hidden = p.dataset.pane !== b.dataset.pane))
    }),
  )
  $$('#shot-tabs button').forEach((b) =>
    b.addEventListener('click', () => {
      shot = b.dataset.shot
      renderShot()
    }),
  )
  $$('.copy').forEach((b) =>
    b.addEventListener('click', async () => {
      try {
        await navigator.clipboard.writeText(b.dataset.copy ?? $(b.dataset.copyFrom).textContent)
        b.textContent = I18N[lang]['install.copied']
        setTimeout(() => (b.textContent = I18N[lang]['install.copy']), 1500)
      } catch {}
    }),
  )
  prefersDark.addEventListener('change', () => {
    applyTheme()
    render()
  })

  const os = detectOS()
  if (os.asset) $('#dl-primary').href = ASSET(os.asset)
  $('#year').textContent = String(new Date().getFullYear())
  render()
})()
