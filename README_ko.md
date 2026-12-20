# Local Eml

[English](README.md) · [한국어](README_ko.md) · [日本語](README_ja.md) · [简体中文](README_zh.md) · **[문서](https://local-eml.runfridge.dev/docs/ko/)** · **[데모 체험](https://local-eml.runfridge.dev/demo/)** · **[웹 버전(베타)](https://local-eml.runfridge.dev/app/)**

[![CI](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml/badge.svg)](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fhwhang0917%2Flocal-eml%2Fbadges%2Fcoverage.json)](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml?query=branch%3Amain)
[![Release](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml/badge.svg)](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)
[![Downloads](https://img.shields.io/github/downloads/hwhang0917/local-eml/total)](https://github.com/hwhang0917/local-eml/releases)

**아웃룩 없이, 인터넷 없이. 지난 Outlook `.pst`, Gmail, `.eml` 메일을 열고 검색하세요.**

Local Eml은 흩어진 지난 메일을 내 컴퓨터 한 곳에 모아 두는 무료 데스크톱 앱입니다. 메일을 받던 프로그램이 없어도, 몇 년이 지나도 찾아서 읽을 수 있습니다.

- **초성으로도 찾아요.** `ㅎㄱ`만 쳐도 한국이 나옵니다. 중국어는 병음(`bj` → 北京), 일본어는 읽는 법(`tokyo` → 東京)으로도 찾고, 일반 전문 검색은 물론 됩니다.
- **메일함은 그대로.** 읽기만 하고 메일함은 절대 바꾸지 않습니다. IMAP으로 쓰기 명령을 하나라도 보내면 빌드마다 도는 테스트가 실패합니다([직접 확인하는 방법](https://local-eml.runfridge.dev/docs/ko/read-only)).
- **무료, 오픈소스.** GPL-3.0. 계정도, 유료 요금제도, 사용 기록 수집도 없습니다.

![Local Eml 라이브러리 화면](docs/intro/img/ko/library.webp)

메일 프로그램이 아니라 보관함입니다. 메일을 쓰거나 보내거나 답장할 수는 없습니다. 메일함이 꽉 찼을 때 오래된 메일을 `.eml` 파일로 옮겨 두면, 나중에 필요할 때 언제든 찾아볼 수 있습니다. 데스크톱 전용이며 내 컴퓨터에서만 접속할 수 있습니다.

**설치 없이 먼저 써 보세요.** 아래 두 가지 모두 실제 앱을 브라우저 안에서 실행합니다. 최신 Chrome이나 Edge가 필요하고 약 30MB를 내려받으며, 아무것도 업로드되지 않습니다.

- [라이브 데모](https://local-eml.runfridge.dev/demo/)는 예시 메일함으로 시작하거나 내 파일을 열 수 있습니다. 탭을 닫으면 모두 초기화됩니다.
- [웹 버전(베타)](https://local-eml.runfridge.dev/app/)은 메일을 그 컴퓨터의 그 브라우저에 보관해 다음에 열어도 남아 있습니다(다른 브라우저나 컴퓨터에서는 빈 상태로 시작합니다). 다만 인터넷 사용 기록을 지우는 등의 경우 브라우저가 지울 수 있으니, 사본을 보관하고 잃으면 안 되는 메일은 내려받은 앱을 사용하세요.

## 할 수 있는 일

- **어디서든 메일 가져오기.** `.eml` 파일이나 폴더, `.zip`, `.mbox`(Google 테이크아웃, Thunderbird), Outlook `.pst`를 넣을 수 있고, IMAP 계정(Outlook.com과 Microsoft 365는 Microsoft로 로그인만 하면 됩니다)이나 S3 버킷(AWS 또는 MinIO, Cloudflare R2, Backblaze B2 같은 S3 호환 서비스)에서 메일을 가져올 수도 있습니다. 메일은 내 컴퓨터 밖으로 나가지 않습니다. 직접 AI 에이전트에게 읽도록 허용한 경우만 예외입니다.
- **모든 메일을 한 번에 검색.** 보낸 사람, 받는 사람, 제목, 본문, 첨부파일 이름까지 찾고, `from:alice`, `has:attachment`, `after:2019` 같은 필터도 쓸 수 있습니다. 한국어·일본어·중국어도 따로 설정할 필요 없고, 발음으로도 찾을 수 있습니다. 한국어는 초성(`ㅎㄱ` → 한국), 중국어는 병음(`bj` → 北京), 일본어는 읽는 법(`tokyo` → 東京, 사전을 따로 내려받으면)으로 찾습니다. 자주 쓰는 검색은 저장해 둘 수 있습니다.
- **원하면 폴더별로 보기.** 폴더 보기는 데스크톱 메일 프로그램처럼 왼쪽에 계정과 폴더, 가운데에 폴더의 메일, 오른쪽에 열린 메일을 보여 줍니다. 폴더는 메일을 가져온 곳을 그대로 따릅니다. 가져오기로 고른 IMAP 폴더, 또는 `.pst`, `.mbox`, `.zip` 안의 폴더입니다.
- **옛 메일도 아무도 모르게 읽기.** 많은 메일에는 열어 본 순간을 보낸 사람에게 알리는 보이지 않는 이미지가 숨어 있고, 이 이미지는 몇 년이 지나도 동작합니다. Local Eml은 외부 이미지를 기본으로 막고 외부 스타일, 글꼴, 스크립트도 불러오지 않으므로, 몇 년 전 메일 속 추적기도 조용합니다. 메일 안에 함께 온 이미지는 그대로 보이고, 나머지는 원할 때 불러올 수 있습니다.
- **안전하게 읽기.** HTML 메일은 격리된 영역에서 열립니다. 링크는 실제로 어디로 가는지 먼저 보여 주고, 피싱 같아 보이는 메일에는 경고가 뜹니다. 한글(HWP, HWPX), 워드, 엑셀, 파워포인트 첨부파일도 앱 안에서 바로 열어 보고, 소스 코드와 Markdown 파일은 보기 좋게 표시하며, zip은 풀지 않고도 안에 든 파일을 볼 수 있습니다. 어떤 메일이든 원본 `.eml` 파일로 내려받을 수도 있습니다.
- **첨부파일 찾기.** 첨부파일 화면에 모든 메일의 파일이 모여 있어서 어느 메일에 붙어 왔는지 몰라도 이름, 종류, 보낸 사람, 날짜로 찾을 수 있습니다. 파일 이름 검색은 zip 첨부파일 안까지 찾습니다.
- **사람별로 보기.** 연락처 화면에 보관함의 모든 사람이 메일을 많이 주고받은 순서로 나옵니다. 사람마다 대화, 보내온 파일, 연락한 시기를 한 페이지에서 보고, 검색에서는 `with:`, `from:me`, `to:me`로 같은 메일을 찾을 수 있습니다.
- **새 메일 받기.** 저장한 IMAP·Outlook 계정에 백그라운드 동기화를 켜 두면, IMAP IDLE을 지원하는 서버에서는 새 메일이 몇 초 안에 들어옵니다. 원하면 데스크톱 알림도 받을 수 있습니다. 비밀번호나 Microsoft 로그인은 암호화해 저장하고, 그 키는 운영체제의 보안 저장소(자격 증명 관리자, 키체인, Linux Secret Service)에 둡니다. 보안 저장소가 없으면 내 계정만 읽을 수 있는 파일에 둡니다.
- **정리하기.** 직접 만든 분류를 포함해 색깔별 분류로 메일을 나눌 수 있습니다. 여러 메일을 골라(Shift를 누르고 클릭하면 사이의 메일이 한 번에 선택됩니다) 한꺼번에 분류하거나, 읽음·안 읽음으로 바꾸거나, 지울 수 있고, 읽던 메일을 바로 지울 수도 있습니다. 메일 전체를 인쇄하거나 PDF로 저장할 수 있습니다. **설정 → 중복 메일**에서 두 번 들어온 메일을 찾아 하나만 남길 수 있습니다.
- **한눈에 보기.** 통계 화면에서 기간별 메일 수, 메일이 오는 시간대, 많이 보낸 사람, 용량을 차지하는 것을 볼 수 있습니다.
- **가지고 다니기.** 라이브러리 전체를 `.zip` 하나로 내보내거나 AWS S3, S3 호환 서비스에 올릴 수 있습니다. 일부만 넘겨야 할 때는 검색 결과나 선택한 메일만 `.eml` 파일, `.mbox` 하나, PDF로 내보내세요.
- **AI 에이전트에게 묻기.** 원하면 Claude처럼 MCP를 지원하는 에이전트가 보관함을 대신 검색하고 읽게 할 수 있습니다. 읽기 전용이고 직접 켜기 전에는 꺼져 있으며, 메일 속 비밀번호와 키는 에이전트에게 넘기기 전에 가립니다.
- **백업하기.** 자동 백업이 매일 또는 매주 새 메일을 외장 드라이브, NAS, 클라우드 동기화 폴더에 복사합니다. 원하면 패스프레이즈로 암호화할 수 있고, 공개 형식인 [age](https://age-encryption.org)를 써서 Local Eml 없이도 열 수 있습니다.
- **오프라인으로 쓰기.** 계정도, 사용 통계도, 텔레메트리도 없습니다. 앱이 인터넷에 연결하는 경우는 IMAP, S3, 업데이트 확인, 직접 불러온 외부 이미지뿐이고, [모든 연결 목록](https://local-eml.runfridge.dev/docs/ko/network)을 문서에 공개해 두었습니다. 오프라인 모드를 켜거나 `--offline`으로 실행하면 이 연결을 모두 막습니다.

라이트·다크 테마를 고를 수 있습니다(컴퓨터 설정을 따를 수도 있습니다). 색각 모드를 켜면 색으로 구분하던 곳에 글자와 무늬가 더해지고, 글자 크기, 읽기 편한 글꼴(Atkinson Hyperlegible, OpenDyslexic), 넓은 간격도 고를 수 있습니다. 자세한 내용은 [`ACCESSIBILITY.md`](ACCESSIBILITY.md)를 참고하세요. 앱과 문서는 한국어, 영어, 일본어, 중국어(간체)로 제공됩니다.

## 성능

평범한 4코어 클라우드 VM에서, 영어·한국어·중국어·일본어로 생성한 메일과 실제 첨부파일로 측정했습니다.

| | 메일 1만 통 | 메일 10만 통 |
|---|---|---|
| 목록 보기 / 페이지 넘기기 | 약 1 ms | 약 1 ms |
| 단어 검색 | 약 5–30 ms | 약 50–290 ms |
| 중국어·일본어 단어 | 약 7–20 ms | 약 55–140 ms |
| 초성, 병음, 일본어 읽는 법 | 약 15–25 ms | 약 160–270 ms |
| 첨부파일 화면 | 약 5–30 ms | 약 50–230 ms |
| 가져오는 중 메모리 | 약 225 MB | 약 280 MB |

검색으로 돌아오거나 다음 페이지로 갈 때는 크기와 상관없이 약 1 ms입니다. 실제 크기 첨부파일이 든 메일 1만 통(3.5 GB)은 1분쯤이면 가져오고, 라이브러리는 메일 용량에 작은 색인만 더한 만큼 차지합니다. 모든 측정값은 [성능](https://local-eml.runfridge.dev/docs/ko/performance) 페이지에 있으며, `make bench`(Docker)로 직접 재 볼 수 있습니다.

## 설치

**내려받아 더블클릭하기.** 운영체제에 맞는 파일을 받아 여세요. 전용 창이 열리고, 창을 닫으면 프로그램도 꺼집니다. 따로 설치하거나 가입할 필요가 없습니다.

- Windows: [`local-eml-windows-amd64.exe`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-amd64.exe)
- macOS: [`local-eml-darwin-arm64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-arm64.app.zip)(Apple 실리콘) 또는 [`-amd64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-amd64.app.zip)(Intel)
- Linux 등 다른 빌드: [최신 릴리스](https://github.com/hwhang0917/local-eml/releases/latest)

Windows와 macOS에서는 처음 열 때 경고가 뜹니다. 넘어가는 방법은 [설치 안내](https://local-eml.runfridge.dev/docs/ko/install#download-and-double-click)에 있습니다.

**백그라운드에서 실행하기.** 명령 하나로 컴퓨터를 켤 때 함께 실행되고 새 IMAP 메일을 계속 받아 오는 서비스로 설치됩니다.

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

설치가 끝나면 <http://localhost:7878>에 접속하세요. 처음에는 세션 토큰을 입력하라고 나오고, 토큰을 출력하는 명령도 함께 보여 줍니다.

**패키지 관리자로 설치하기.** 설치한 뒤 `local-eml install`을 실행하면 백그라운드에서 돌아갑니다.

| 시스템 | 명령 |
|---|---|
| macOS, Linux | `brew install hwhang0917/tap/local-eml` |
| Windows (Scoop) | `scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket`<br>`scoop install hwhang0917/local-eml` |
| Windows (winget) | `winget install hwhang0917.LocalEml` |
| Arch Linux | `yay -S local-eml-bin` |
| Debian, Ubuntu, Fedora | [릴리스 페이지](https://github.com/hwhang0917/local-eml/releases/latest)의 `.deb`, `.rpm` |

**AI 에이전트에게 맡겨도 됩니다.** Claude Code, Codex처럼 명령을 실행할 수 있는 AI 에이전트에 아래 문장을 붙여 넣으세요. 무엇이든 바꾸기 전에 어떤 방법(더블클릭, 백그라운드 서비스, 패키지 관리자)으로 설치할지 먼저 물어봅니다.

```text
https://local-eml.runfridge.dev/SKILL.md 를 읽고 이 컴퓨터에 Local Eml을 설치해 줘.
```

포트 변경, 업데이트, 파일 확인, 삭제 방법은 [설치 안내](https://local-eml.runfridge.dev/docs/ko/install)에 있습니다.

## 문서

따라 하기:

- [.eml 파일 열기](https://local-eml.runfridge.dev/docs/ko/how-to/open-eml-files)
- [Google 테이크아웃 .mbox 보기](https://local-eml.runfridge.dev/docs/ko/how-to/takeout-mbox)
- [Outlook 없이 .pst 열기](https://local-eml.runfridge.dev/docs/ko/how-to/pst-without-outlook)
- [Gmail 용량 확보하기](https://local-eml.runfridge.dev/docs/ko/how-to/free-up-gmail)

[전체 문서](https://local-eml.runfridge.dev/docs/ko/)에는 [메일 가져오기](https://local-eml.runfridge.dev/docs/ko/import), [내보내기와 백업](https://local-eml.runfridge.dev/docs/ko/backup), 초성검색을 포함한 [검색](https://local-eml.runfridge.dev/docs/ko/search), [첨부파일 둘러보기](https://local-eml.runfridge.dev/docs/ko/attachments), [연락처](https://local-eml.runfridge.dev/docs/ko/contacts), [라이브러리 통계](https://local-eml.runfridge.dev/docs/ko/stats), [새 메일 받기](https://local-eml.runfridge.dev/docs/ko/sync), [스팸·피싱 경고](https://local-eml.runfridge.dev/docs/ko/spam-phishing), [MCP로 AI 에이전트 연결하기](https://local-eml.runfridge.dev/docs/ko/ai-agents), [데이터 보관 위치](https://local-eml.runfridge.dev/docs/ko/privacy), [설정](https://local-eml.runfridge.dev/docs/ko/settings), [명령어](https://local-eml.runfridge.dev/docs/ko/cli), [문제 해결](https://local-eml.runfridge.dev/docs/ko/troubleshooting)이 정리되어 있습니다.

## 기여하기

소스에서 빌드하고 실행하는 방법은 [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md)에 있습니다. 이슈나 풀 리퀘스트를 올리기 전에 [`CONTRIBUTING.md`](CONTRIBUTING.md)를 읽어 주세요. 접근성 목표와 알려진 한계, 불편 신고 방법은 [`ACCESSIBILITY.md`](ACCESSIBILITY.md)(영어)에 있습니다. 사용한 오픈소스 라이브러리의 라이선스는 앱의 **설정 → 정보**에서 볼 수 있습니다.

## 라이선스

[GNU General Public License v3.0](LICENSE)
