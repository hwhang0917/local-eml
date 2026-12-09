/* Static landing page: language switch, screenshot tabs, OS-aware download, copy buttons. */
;(() => {
  const REPO = 'https://github.com/hwhang0917/local-eml'
  const ASSET = (name) => `${REPO}/releases/latest/download/${name}`

  const I18N = {
    en: {
      'nav.screens': 'Screens',
      'nav.install': 'Download',
      'nav.features': 'Features',
      'nav.demo': 'Demo',
      'nav.app': 'Web app',
      'nav.docs': 'Docs',
      'hero.eyebrow': 'Free, open-source EML viewer',
      'hero.title': '<span class="line">Open your old mail.</span><span class="line">Keep it on your own disk.</span>',
      'hero.lead':
        'A viewer and archive for <code>.eml</code>, <code>.mbox</code> and <code>.pst</code> files on Windows, macOS and Linux. Pull messages out of an overflowing mailbox, search them, and read them any time. One file to run, no account, nothing leaves your machine.',
      'hero.download': 'Download',
      'hero.demo': 'Try it in your browser',
      'hero.app': 'Web version (beta): keeps your mail in the browser',
      'hero.github': 'View on GitHub',
      'hero.other': 'Other platforms',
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
      'install.svc.title': 'Want it running all the time?',
      'install.svc.sub':
        'One line installs it as a background service that starts on boot and keeps fetching new IMAP mail. It downloads the latest release and verifies it first.',
      'install.copy': 'Copy',
      'install.copied': 'Copied',
      'install.pkg.title': 'Or use your package manager',
      'install.pkg.sub': 'It keeps Local Eml updated for you. Afterwards, run <code>local-eml install</code> once to start it in the background.',
      'install.pkg.deb': `Download from the <a href="${REPO}/releases/latest">release page</a>²`,
      'install.pkg.note': "¹ The winget listing is waiting for Microsoft's review. ² From version 0.19.0.",
      'features.title': 'What it does',
      'f.import.t': 'Import anything',
      'f.import.b':
        '<code>.eml</code> files, folders, <code>.zip</code>, <code>.mbox</code> (Google Takeout, Thunderbird), Outlook <code>.pst</code>, an IMAP account (any folders you pick), or an S3 bucket on AWS, MinIO, R2 or B2. Duplicates are skipped by hash.',
      'f.search.t': 'Search that speaks CJK',
      'f.search.b':
        'Full-text search over sender, subject, body and attachment names, with filters like <code>from:</code> and <code>has:attachment</code> that you can save. Korean, Japanese and Chinese work out of the box, and typing just the initial consonants (<code>ㅎㄱ</code> → 한국) finds it too.',
      'f.private.t': 'Private by design',
      'f.private.b':
        'Listens only on <code>127.0.0.1</code>. No account, no telemetry, no cloud. IMAP passwords are never stored unless you opt in, and then only encrypted, with the key kept in your system\'s keychain where there is one.',
      'f.safe.t': 'Reads HTML safely',
      'f.safe.b': 'Messages render in a sandboxed frame with remote images blocked by default, so tracking pixels stay blind.',
      'f.sync.t': 'Keeps up with new mail',
      'f.sync.b':
        'Turn on background sync for an IMAP profile and new mail lands within seconds on servers with IMAP IDLE, with an optional desktop notification. Read-only: your mailbox is never modified.',
      'f.export.t': 'Yours to take with you',
      'f.export.b': 'Export the whole library as a single <code>.zip</code> or push it to S3, or export just a search\'s results. Automatic backups copy new mail into a folder every day or week.',
      'f.attach.t': 'Every attachment in one place',
      'f.attach.b': 'One table of every file in every message. Filter by name, type, sender or date, sort by size, and preview Hangul (HWP), Word, Excel, code and Markdown files, or see what\'s inside a zip, right in the app.',
      'f.stats.t': 'See what you have',
      'f.stats.b': 'Charts of your mail over time, a weekday-by-hour grid of when it arrives, top senders and domains, and what takes up space.',
      'f.tidy.t': 'Tidy up and print',
      'f.tidy.b': 'Put mail in colour categories, including your own. Select many messages to categorize them, mark them read or unread or delete them. Print a message or save it as a PDF, and merge mail you imported twice.',
      'f.people.t': 'Everyone you\'ve written to',
      'f.people.b': 'A page for each person with your conversations, the files they sent and when you were in touch. Search mail with someone using <code>with:</code>, or your own with <code>from:me</code>.',
      'f.agents.t': 'Ask an AI agent, if you want',
      'f.agents.b': 'Let Claude or another MCP agent search and read your archive for you. Read-only, off until you turn it on, and passwords and keys in your mail are masked before the agent sees them.',
      'f.layout.t': 'List or folders, light or dark',
      'f.layout.b': 'Keep one list of all your mail, or switch to folder view with accounts, folders and a reading pane side by side. Pick a light or dark theme, or follow your computer.',
      'not.t': "What it isn't:",
      'not.b':
        "a mail client. You can't compose, send or reply. Keep your usual client for daily mail; use Local Eml for the mail you want to keep but not carry.",
      'foot.contrib': 'Contributing',
      'foot.releases': 'Releases',
      os: { windows: 'for Windows', mac: 'for macOS', linux: 'for Linux' },
      title: 'Local Eml — free, open-source EML viewer for Windows, macOS and Linux',
    },
    ko: {
      'nav.screens': '화면',
      'nav.install': '다운로드',
      'nav.features': '기능',
      'nav.demo': '데모',
      'nav.app': '웹 앱',
      'nav.docs': '문서',
      'hero.eyebrow': '무료 오픈소스 EML 뷰어',
      'hero.title': '<span class="line">오래된 메일을 열어 보고,</span><span class="line">내 PC에 그대로 보관하세요.</span>',
      'hero.lead':
        'Windows·macOS·Linux에서 <code>.eml</code>, <code>.mbox</code>, <code>.pst</code> 파일을 열어 보고 보관하는 뷰어입니다. 가득 찬 메일함에서 메일을 꺼내 검색하고 언제든 읽으세요. 실행 파일 하나, 계정 없음, 데이터는 내 PC를 벗어나지 않습니다.',
      'hero.download': '다운로드',
      'hero.demo': '브라우저에서 체험하기',
      'hero.app': '웹 버전(베타): 메일을 브라우저에 보관',
      'hero.github': 'GitHub에서 보기',
      'hero.other': '다른 플랫폼',
      'hero.badges': 'Windows · macOS · Linux · GPL-3.0',
      'screens.title': '조용히 읽을 수 있는 곳',
      'screens.sub': '평소 쓰는 브라우저에서 열리지만, 모든 것이 내 컴퓨터(127.0.0.1) 안에서만 돌아갑니다. 서버가 아니라 앱처럼 쓸 수 있게 만들었습니다.',
      'screens.library': '라이브러리',
      'screens.search': '검색',
      'screens.viewer': '읽기',
      'screens.stats': '통계',
      'screens.import': '가져오기',
      'screens.attachments': '첨부파일',
      'screens.cap.attachments': '모든 메일의 첨부파일을 한 표에. 종류나 보낸 사람으로 거르고, 크기순으로 정렬하고, 붙어 온 메일을 바로 엽니다.',
      'screens.contacts': '연락처',
      'screens.cap.contacts': '보관함의 모든 사람을 메일을 많이 주고받은 순서로. 자주 찾는 사람은 별표하고, 내가 메일을 보낸 사람만 골라 볼 수도 있습니다. 사람을 누르면 대화와 보내온 파일이 나옵니다.',
      'screens.folders': '폴더',
      'screens.cap.folders': '원하면 폴더 보기로: 왼쪽에 계정과 폴더, 가운데에 폴더의 메일, 옆에 열린 메일. 폴더는 메일을 가져온 곳을 그대로 따릅니다.',
      'screens.cap.library': '대화별 묶기, 별표, 색상 분류, 읽음 표시까지 한 화면에. 여러 줄을 골라 한꺼번에 표시하거나 지울 수 있습니다.',
      'screens.cap.search': '본문까지 찾고, 찾은 단어는 강조해서 보여 줍니다. <code>from:</code>, <code>has:attachment</code>, <code>after:</code> 같은 필터도 쓸 수 있고, 초성만 입력해도 찾아냅니다. 검색은 저장해 두거나 결과만 .zip, .mbox, PDF로 내보낼 수 있습니다.',
      'screens.cap.viewer': 'HTML 메일은 격리된 영역에서, 외부 이미지는 막힌 채로. 대화 전체가 한 번의 클릭 거리에 있고, 인쇄와 삭제도 바로 할 수 있습니다.',
      'screens.cap.stats': '기간별 메일 수, 메일이 오는 시간대, 많이 보낸 사람, 용량을 차지하는 것까지. 무엇을 남길지 정할 때 유용합니다.',
      'screens.cap.import': '파일·폴더·압축 파일을 끌어다 놓거나 S3와 IMAP에서 바로 가져옵니다. 저장한 계정은 카드로 모여 있고, 스위치 하나로 백그라운드 동기화를 켭니다.',
      'install.title': '내려받아 더블클릭',
      'install.sub': '설치 프로그램도 계정도 없습니다. 내 운영체제에 맞는 파일을 내려받아 열면 Local Eml이 전용 창으로 나타납니다. 다 보고 창을 닫으면 그걸로 끝, 뒤에서 돌아가는 건 없습니다.',
      'install.win':
        `<a href="${ASSET('local-eml-windows-amd64.exe')}"><code>local-eml-windows-amd64.exe</code></a>를 내려받아 더블클릭하세요. 처음 한 번은 아직 알려지지 않은 파일이라 "Windows의 PC 보호" 창이 뜰 수 있습니다. <strong>추가 정보 → 실행</strong>을 선택하세요.`,
      'install.mac':
        `<a href="${ASSET('local-eml-darwin-arm64.app.zip')}"><code>local-eml-darwin-arm64.app.zip</code></a>(Apple silicon) 또는 <a href="${ASSET('local-eml-darwin-amd64.app.zip')}"><code>local-eml-darwin-amd64.app.zip</code></a>(Intel)를 내려받아 압축을 풀고 <strong>Local Eml</strong>을 더블클릭하세요. 개발자를 확인할 수 없다고 나오면 <strong>시스템 설정 → 개인정보 보호 및 보안</strong>에서 <strong>그래도 열기</strong>를 누른 뒤 다시 여세요.`,
      'install.linux': `<a href="${ASSET('local-eml-linux-amd64')}"><code>local-eml-linux-amd64</code></a>를 내려받아 실행 권한을 주고(<code>chmod +x</code>) 실행하세요. 브라우저에서 열립니다.`,
      'install.howto':
        '따라하기: <a href="docs/ko/how-to/open-eml-files">.eml 파일 열기</a> · <a href="docs/ko/how-to/takeout-mbox">Google 테이크아웃 .mbox 가져오기</a> · <a href="docs/ko/how-to/pst-without-outlook">Outlook 없이 .pst 열기</a> · <a href="docs/ko/how-to/free-up-gmail">Gmail 용량 확보하기</a>',
      'install.svc.title': '항상 켜 두고 싶다면',
      'install.svc.sub': '한 줄이면 부팅 시 자동으로 시작되고 새 IMAP 메일을 계속 받아오는 백그라운드 서비스로 설치됩니다. 최신 릴리스를 내려받아 무결성을 먼저 확인합니다.',
      'install.copy': '복사',
      'install.copied': '복사됨',
      'install.pkg.title': '패키지 관리자로 설치하기',
      'install.pkg.sub': '업데이트는 패키지 관리자가 알아서 해 줍니다. 설치한 뒤 <code>local-eml install</code>을 한 번 실행하면 백그라운드에서 돌아갑니다.',
      'install.pkg.deb': `<a href="${REPO}/releases/latest">릴리스 페이지</a>에서 내려받기²`,
      'install.pkg.note': '¹ winget 등록은 Microsoft 심사를 기다리는 중입니다. ² 0.19.0 버전부터 제공됩니다.',
      'features.title': '이런 걸 합니다',
      'f.import.t': '무엇이든 가져오기',
      'f.import.b':
        '<code>.eml</code> 파일, 폴더, <code>.zip</code>, <code>.mbox</code>(Google 테이크아웃, Thunderbird), Outlook <code>.pst</code>, IMAP 계정(고른 폴더 모두), 그리고 AWS·MinIO·R2·B2의 S3 버킷. 중복은 해시로 걸러냅니다.',
      'f.search.t': '한글에 강한 검색',
      'f.search.b':
        '보낸 사람, 제목, 본문, 첨부파일 이름을 한 번에 검색하고 <code>from:</code>, <code>has:attachment</code> 같은 필터도 쓰고 저장해 둘 수 있습니다. 한국어·일본어·중국어가 그대로 검색되고, 초성만 입력해도(<code>ㅎㄱ</code> → 한국) 찾아냅니다.',
      'f.private.t': '내 정보는 내 컴퓨터에만',
      'f.private.b':
        '내 컴퓨터(<code>127.0.0.1</code>)에서 오는 접속만 받습니다. 계정도, 사용 기록 수집도, 클라우드도 없습니다. IMAP 비밀번호는 직접 켜지 않는 한 저장하지 않고, 켜더라도 암호화하며 그 키는 운영체제의 보안 저장소(없으면 내 계정만 읽을 수 있는 파일)에 둡니다.',
      'f.safe.t': 'HTML도 안전하게',
      'f.safe.b': '메일은 격리된 영역에 표시되고 외부 이미지는 기본으로 막혀 있어서, 메일을 열었는지 몰래 확인하는 추적 이미지가 동작하지 않습니다.',
      'f.sync.t': '새 메일도 놓치지 않게',
      'f.sync.b': 'IMAP 프로필에 백그라운드 동기화를 켜 두면, IMAP IDLE을 지원하는 서버에서는 새 메일이 몇 초 안에 들어오고 데스크톱 알림도 받을 수 있습니다. 읽기 전용이라 메일함은 절대 건드리지 않습니다.',
      'f.export.t': '언제든 들고 나갈 수 있게',
      'f.export.b': '라이브러리 전체를 <code>.zip</code> 하나로 내려받거나 S3에 올리고, 검색 결과만 골라 내보낼 수도 있습니다. 자동 백업은 매일 또는 매주 새 메일을 폴더에 복사합니다.',
      'f.attach.t': '첨부파일을 한곳에서',
      'f.attach.b': '모든 메일의 첨부파일이 한 표에. 이름, 종류, 보낸 사람, 날짜로 거르고, 크기순으로 정렬하고, 한글(HWP)·워드·엑셀·코드·Markdown 파일도 앱 안에서 바로 열어 보고, zip 안에 든 파일도 확인합니다.',
      'f.stats.t': '한눈에 보는 통계',
      'f.stats.b': '기간별 메일 수 그래프, 요일·시간대별로 메일이 오는 때, 많이 보낸 사람과 도메인, 용량을 차지하는 것까지 보여 줍니다.',
      'f.tidy.t': '정리하고 인쇄하기',
      'f.tidy.b': '직접 만든 분류를 포함해 색깔별 분류로 메일을 나눕니다. 여러 메일을 골라 한꺼번에 분류하거나, 읽음·안 읽음으로 바꾸거나, 지웁니다. 메일을 인쇄하거나 PDF로 저장하고, 두 번 들어온 메일은 하나로 합칩니다.',
      'f.people.t': '주고받은 사람별로',
      'f.people.b': '사람마다 대화, 보내온 파일, 연락한 시기를 한 페이지에. 특정 사람과의 메일은 <code>with:</code>로, 내가 보낸 메일은 <code>from:me</code>로 찾습니다.',
      'f.agents.t': '원하면 AI 에이전트에게',
      'f.agents.b': 'Claude 같은 MCP 에이전트가 보관함을 대신 검색하고 읽게 할 수 있습니다. 읽기 전용이고 직접 켜기 전에는 꺼져 있으며, 메일 속 비밀번호와 키는 에이전트에게 넘기기 전에 가립니다.',
      'f.layout.t': '목록이나 폴더로, 라이트나 다크로',
      'f.layout.b': '모든 메일을 한 목록으로 보거나, 계정·폴더·읽기 창이 나란히 있는 폴더 보기로 바꿀 수 있습니다. 테마는 라이트, 다크, 또는 컴퓨터 설정을 따르게 고릅니다.',
      'not.t': '이런 건 아닙니다:',
      'not.b': '메일 클라이언트가 아닙니다. 쓰기·보내기·답장은 할 수 없어요. 평소 메일은 쓰던 클라이언트에서, 오래 남길 메일만 Local Eml에 보관하세요.',
      'foot.contrib': '기여하기',
      'foot.releases': '릴리스',
      os: { windows: 'Windows용', mac: 'macOS용', linux: 'Linux용' },
      title: 'Local Eml — 무료 오픈소스 EML 뷰어 (Windows·macOS·Linux)',
    },
    ja: {
      'nav.screens': '画面',
      'nav.install': 'ダウンロード',
      'nav.features': '機能',
      'nav.demo': 'デモ',
      'nav.app': 'Web版',
      'nav.docs': 'ドキュメント',
      'hero.eyebrow': '無料・オープンソースのEMLビューア',
      'hero.title': '<span class="line">古いメールを開いて、</span><span class="line">自分のPCに保管する。</span>',
      'hero.lead':
        'Windows・macOS・Linuxで<code>.eml</code>、<code>.mbox</code>、<code>.pst</code>ファイルを開いて保管できるビューアです。いっぱいになったメールボックスからメールを取り出し、検索して、いつでも読めます。実行ファイルは1つだけ。アカウントは不要で、データがPCの外に出ることはありません。',
      'hero.download': 'ダウンロード',
      'hero.demo': 'ブラウザで試す',
      'hero.app': 'Web版（ベータ）：メールをブラウザに保存',
      'hero.github': 'GitHubで見る',
      'hero.other': 'ほかのプラットフォーム',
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
      'install.svc.title': '常に起動しておきたい場合',
      'install.svc.sub':
        '1行のコマンドで、起動時に自動で立ち上がり、新着のIMAPメールを受信し続けるバックグラウンドサービスとしてインストールできます。最新リリースをダウンロードし、先に検証を行います。',
      'install.copy': 'コピー',
      'install.copied': 'コピーしました',
      'install.pkg.title': 'パッケージマネージャーでインストールする',
      'install.pkg.sub': 'アップデートはパッケージマネージャーが行います。インストール後に<code>local-eml install</code>を一度実行すると、バックグラウンドで動きます。',
      'install.pkg.deb': `<a href="${REPO}/releases/latest">リリースページ</a>からダウンロード²`,
      'install.pkg.note': '¹ wingetへの登録はMicrosoftの審査待ちです。 ² バージョン0.19.0から提供されます。',
      'features.title': 'できること',
      'f.import.t': '何でもインポート',
      'f.import.b':
        '<code>.eml</code>ファイル、フォルダ、<code>.zip</code>、<code>.mbox</code>（Google データエクスポート、Thunderbird）、Outlookの<code>.pst</code>、IMAPアカウント（選んだフォルダーすべて）、そしてAWS・MinIO・R2・B2のS3バケット。重複はハッシュで判定してスキップします。',
      'f.search.t': '日本語もそのまま検索',
      'f.search.b':
        '差出人、件名、本文、添付ファイル名をまとめて検索し、<code>from:</code>や<code>has:attachment</code>などのフィルターも保存して使えます。日本語・韓国語・中国語は設定なしで検索でき、ハングルは初声だけの入力（<code>ㅎㄱ</code> → 한국）でも見つかります。',
      'f.private.t': '情報は自分のコンピューターだけに',
      'f.private.b':
        '接続を受け付けるのは自分のコンピューター（<code>127.0.0.1</code>）からだけ。アカウントも、利用状況の収集も、クラウドもありません。IMAPパスワードは自分でオンにしない限り保存されず、保存する場合も暗号化され、その鍵はOSの安全な保管場所（ない場合は自分だけが読めるファイル）に置かれます。',
      'f.safe.t': 'HTMLも安全に表示',
      'f.safe.b': 'メールは制限をかけた領域に表示され、外部画像は既定でブロックされるため、開封を確かめるトラッキング画像は機能しません。',
      'f.sync.t': '新着メールにも対応',
      'f.sync.b':
        'IMAPプロファイルでバックグラウンド同期をオンにすると、IMAP IDLEに対応したサーバーでは新着メールが数秒で届き、デスクトップ通知も受け取れます。読み取り専用なので、メールボックスが変更されることはありません。',
      'f.export.t': 'いつでも持ち出せる',
      'f.export.b': 'ライブラリ全体を1つの<code>.zip</code>としてエクスポートするかS3に送れるほか、検索結果だけをエクスポートすることもできます。自動バックアップは毎日または毎週、新しいメールをフォルダにコピーします。',
      'f.attach.t': '添付ファイルを一か所で',
      'f.attach.b': 'すべてのメールの添付ファイルを1つの表に。名前、種類、差出人、日付で絞り込み、サイズ順に並べ、ハングル（HWP）、Word、Excel、コード、Markdownのファイルもアプリ内でプレビューし、ZIPの中身も確認できます。',
      'f.stats.t': '全体を一目で',
      'f.stats.b': 'メール数の推移のグラフ、曜日と時間帯ごとの届き方、上位の差出人とドメイン、何が容量を使っているかを表示します。',
      'f.tidy.t': '整理と印刷',
      'f.tidy.b': '自分で作ったものも含め、色分けカテゴリでメールを分けられます。複数のメールを選んでまとめて分類したり、既読・未読にしたり、削除したりできます。メールを印刷したりPDFとして保存したりでき、2回取り込まれたメールは1つにまとめられます。',
      'f.people.t': 'やり取りした人ごとに',
      'f.people.b': '人ごとに会話、送られてきたファイル、連絡を取っていた時期を1ページに。特定の人とのメールは<code>with:</code>で、自分が送ったメールは<code>from:me</code>で探せます。',
      'f.agents.t': '必要ならAIエージェントに',
      'f.agents.b': 'ClaudeなどのMCPエージェントに、アーカイブを代わりに検索して読ませられます。読み取り専用で、自分でオンにするまではオフ。メール内のパスワードやキーは、エージェントに渡す前に伏せられます。',
      'f.layout.t': '一覧かフォルダー、ライトかダーク',
      'f.layout.b': 'すべてのメールを1つの一覧で見るか、アカウント、フォルダー、閲覧ウィンドウが並ぶフォルダー表示に切り替えられます。テーマはライト、ダーク、またはパソコンの設定に合わせて選べます。',
      'not.t': 'できないこと：',
      'not.b':
        'メールクライアントではありません。作成、送信、返信はできません。日々のメールはいつものクライアントで、手元に残しておきたいメールはLocal Emlで。',
      'foot.contrib': 'コントリビュート',
      'foot.releases': 'リリース',
      os: { windows: 'Windows版', mac: 'macOS版', linux: 'Linux版' },
      title: 'Local Eml — 無料・オープンソースのEMLビューア（Windows・macOS・Linux）',
    },
  }

  const LANGS = Object.keys(I18N)
  // Locales without their own screenshots borrow another locale's.
  const SHOT_LANG = {}

  const $ = (s, r = document) => r.querySelector(s)
  const $$ = (s, r = document) => Array.from(r.querySelectorAll(s))
  const prefersDark = matchMedia('(prefers-color-scheme: dark)')

  function detectLang() {
    const q = new URLSearchParams(location.search).get('lang')
    if (LANGS.includes(q)) return q
    try {
      const s = localStorage.getItem('intro-lang')
      if (LANGS.includes(s)) return s
    } catch {}
    const browser = navigator.language?.toLowerCase().split('-')[0]
    return LANGS.includes(browser) ? browser : 'en'
  }

  let lang = detectLang()
  let shot = 'viewer' // the hero already shows the library

  function shotSrc(name, dark) {
    return `img/${SHOT_LANG[lang] || lang}${dark ? '-dark' : ''}/${name}.webp`
  }

  function render() {
    const t = I18N[lang]
    document.documentElement.lang = lang
    document.title = t.title
    $$('[data-i18n]').forEach((el) => {
      const v = t[el.dataset.i18n]
      if (v !== undefined) el.innerHTML = v
    })
    $$('.lang button').forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.lang === lang)))
    // The demo and web-version pages pick up the language from their links.
    for (const page of ['demo/', 'app/']) {
      $$(`a[href^="${page}"]`).forEach((el) => (el.href = lang === 'en' ? page : `${page}?lang=${lang}`))
    }
    $('#hero-img').src = shotSrc('library', prefersDark.matches)
    $('#hero-img').alt = t['screens.cap.library'].replace(/<[^>]+>/g, '')
    $('#dl-os').textContent = t.os[detectOS().key] || ''
    renderShot()
  }

  function renderShot() {
    const t = I18N[lang]
    $$('#shot-tabs [role=tab]').forEach((b) => b.setAttribute('aria-selected', String(b.dataset.shot === shot)))
    $('#shot-img').src = shotSrc(shot, false)
    $('#shot-caption').innerHTML = t[`screens.cap.${shot}`]
    $('#shot-img').alt = t[`screens.cap.${shot}`].replace(/<[^>]+>/g, '')
  }

  function detectOS() {
    const ua = navigator.userAgent
    if (/Windows/i.test(ua)) return { key: 'windows', asset: 'local-eml-windows-amd64.exe' }
    if (/Mac OS X|Macintosh/i.test(ua)) return { key: 'mac', asset: 'local-eml-darwin-arm64.app.zip' }
    if (/Linux/i.test(ua)) return { key: 'linux', asset: 'local-eml-linux-amd64' }
    return { key: '', asset: '' }
  }

  $$('.lang button').forEach((b) =>
    b.addEventListener('click', () => {
      lang = b.dataset.lang
      try {
        localStorage.setItem('intro-lang', lang)
      } catch {}
      history.replaceState(null, '', lang === 'en' ? location.pathname : `?lang=${lang}`)
      render()
    }),
  )
  $$('#shot-tabs [role=tab]').forEach((b) =>
    b.addEventListener('click', () => {
      shot = b.dataset.shot
      renderShot()
    }),
  )
  $$('.copy').forEach((b) =>
    b.addEventListener('click', async () => {
      try {
        await navigator.clipboard.writeText(b.dataset.copy)
        b.textContent = I18N[lang]['install.copied']
        setTimeout(() => (b.textContent = I18N[lang]['install.copy']), 1500)
      } catch {}
    }),
  )
  prefersDark.addEventListener('change', render)

  const os = detectOS()
  if (os.asset) $('#dl-primary').href = ASSET(os.asset)
  $('#year').textContent = String(new Date().getFullYear())
  render()
})()
