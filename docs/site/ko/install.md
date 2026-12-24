# 설치

Local Eml을 실행하는 방법은 두 가지입니다.

- **[내려받아 더블클릭하기](#download-and-double-click).** 설치할 것이 없고, 창이 열려 있는 동안만 실행됩니다. Windows와 macOS에서 가장 쉬운 방법입니다.
- **[백그라운드에서 실행하기](#background-service).** 컴퓨터를 켜면 함께 실행되고, 새 IMAP 메일을 계속 받아 오며, 언제든 <http://localhost:7878>에서 열 수 있습니다. 설치 스크립트나 패키지 관리자로 설치합니다.

잘 모르겠다면 첫 번째 방법으로 시작하세요. 나중에 바꿔도 메일은 그대로 남습니다.

## 내려받아 더블클릭하기 {#download-and-double-click}

**Windows:** [`local-eml-windows-amd64.exe`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-amd64.exe)를 받아 더블클릭하세요. (ARM 노트북은 [`-arm64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-arm64.exe)) 처음 열 때 **"Windows의 PC 보호"** 창이 뜰 수 있습니다. 아직 많이 쓰이지 않은 새 프로그램이면 어떤 것이든 뜨는 창입니다. **추가 정보**를 누르고 **실행**을 누르세요.

**macOS:** Apple 실리콘은 [`local-eml-darwin-arm64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-arm64.app.zip), Intel은 [`local-eml-darwin-amd64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-amd64.app.zip)을 받으세요. 압축을 풀고 **Local Eml**을 더블클릭합니다. Apple의 공증을 받지 않은 앱이라 개발자를 확인할 수 없다는 메시지가 뜹니다. **시스템 설정 → 개인정보 보호 및 보안**에서 Local Eml 관련 메시지의 **그래도 열기**를 누르고 앱을 다시 여세요. (macOS 14 이하는 앱을 오른쪽 클릭하고 **열기**)

**Linux:** [`local-eml-linux-amd64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64)(또는 [`-arm64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-arm64))를 받아 `chmod +x`로 실행 권한을 주고 실행하세요.

Local Eml이 자체 창으로 열립니다. 창을 닫으면 프로그램도 꺼지고, 남는 것은 없습니다. 열려 있는 동안 다시 더블클릭하면 프로그램이 하나 더 뜨지 않고 그 창이 앞으로 나옵니다. 트레이 아이콘에는 **Local Eml 열기**와 **종료**가 있습니다.

이 창은 시스템의 웹 뷰를 사용합니다. Windows에서는 WebView2 런타임(Windows 11에 기본 포함, Windows 10은 Edge와 함께 설치됨), macOS에서는 추가로 필요한 것이 없고, Linux에서는 GTK 4와 WebKitGTK 6.0(Debian 12 / Ubuntu 24.04 이상의 `libgtk-4-1`, `libwebkitgtk-6.0-4`)이 필요합니다. 없으면 Chrome이나 Edge 창으로 열리고, 창을 닫은 뒤 15초쯤 지나 꺼집니다. 항상 브라우저 창을 쓰려면 `LOCAL_EML_WINDOW=browser`로 설정하세요. 백그라운드 서비스가 이미 실행 중이라면 프로그램을 하나 더 띄우지 않고 서비스 화면을 엽니다. 열 때마다 빈 상태로 시작하고 아무것도 남기지 않으려면 [임시 세션](./privacy#임시-세션)을 참고하세요.

## 백그라운드에서 실행하기 {#background-service}

### 설치 스크립트 (추천) {#install-script}

명령 하나로 최신 릴리스를 내려받아 바뀌지 않았는지 확인하고, 컴퓨터를 켤 때 자동으로 실행되도록 등록합니다.

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

설치가 끝나면 <http://localhost:7878>에 접속하세요. 처음에는 세션 토큰을 입력하라고 나오고, 토큰을 출력하는 명령도 함께 보여 줍니다. 그 명령을 터미널(또는 명령 프롬프트)에 붙여 넣어 실행하고, 출력된 토큰을 화면에 붙여 넣으면 됩니다. 토큰이 왜 필요한지는 [세션 토큰](./cli#session-token)에 설명해 두었습니다.

다른 포트를 쓰려면 먼저 `LOCAL_EML_PORT`를 지정하세요. `LOCAL_EML_PORT=9000 curl … | sh`, PowerShell에서는 `$env:LOCAL_EML_PORT=9000`입니다. 어떤 포트를 쓰든 내 컴퓨터에서만 접속할 수 있습니다.

### 패키지 관리자 {#package-managers}

패키지 관리자로 설치하면 업데이트도 패키지 관리자가 맡습니다.

| 시스템 | 명령 |
|---|---|
| macOS, Linux (Homebrew) | `brew install hwhang0917/tap/local-eml` |
| Windows (Scoop) | `scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket`<br>`scoop install hwhang0917/local-eml` |
| Windows (winget) | `winget install hwhang0917.LocalEml` |
| Arch Linux, Manjaro (AUR) | `yay -S local-eml-bin` |
| Debian, Ubuntu, Fedora¹ | .deb 또는 .rpm 내려받기, 아래 참고 |

Debian, Ubuntu:

```bash
curl -fLO https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.deb
sudo apt install ./local-eml-linux-amd64.deb
```

Fedora, RHEL:

```bash
sudo dnf install https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.rpm
```

설치한 뒤 다음 명령을 한 번 실행하면 컴퓨터를 켤 때 함께 실행됩니다.

```bash
local-eml install
```

¹ ARM에서는 `amd64`를 `arm64`로 바꾸세요. openSUSE에서는 .rpm 링크로 `sudo zypper install`을 실행하세요.

## AI 에이전트에게 맡기기 {#ask-your-agent}

Claude Code, Codex처럼 컴퓨터에서 명령을 실행할 수 있는 AI 에이전트를 쓴다면 아래 문장을 붙여 넣으세요.

```text
https://local-eml.runfridge.dev/SKILL.md 를 읽고 이 컴퓨터에 Local Eml을 설치해 줘.
```

에이전트는 [에이전트용 설치 안내](https://local-eml.runfridge.dev/SKILL.md)를 읽고 컴퓨터 환경을 확인합니다. 무엇이든 바꾸기 전에 위 방법 중 무엇을 쓸지, 즉 내려받아 더블클릭, 백그라운드 서비스, 패키지 관리자 중에서 먼저 물어봅니다. 이 페이지에 있는 명령만 사용합니다.

## 설치 없이 브라우저에서 쓰기 {#browser}

[데모와 웹 버전](./web-version)은 Chrome이나 Edge 탭 안에서 실제 앱을 실행하므로 설치할 것이 없습니다. IMAP, S3, 백업, AI 에이전트는 쓸 수 없습니다.

## 업데이트

| 설치 방법 | 업데이트 방법 |
|---|---|
| 설치 스크립트 | **설정 → 정보 → 업데이트 확인**. 서비스는 알아서 다시 시작됩니다. |
| 더블클릭 | 새 파일을 받아 기존 파일 대신 쓰세요. |
| Homebrew | `brew upgrade local-eml` |
| Scoop | Local Eml을 종료한 뒤 `scoop update local-eml` |
| winget | `winget upgrade hwhang0917.LocalEml` |
| AUR | AUR 도우미로 업데이트(예: `yay -Syu`) |
| .deb / .rpm | 설치 명령을 다시 실행 |

패키지 관리자로 설치했다면 앱 안의 업데이트 기능은 꺼지고, 대신 쓸 명령을 알려 줍니다. `local-eml install`도 실행해 두었다면, 업데이트 뒤 한 번 더 실행해 서비스가 새 버전으로 돌게 하세요.

### 앱이 업데이트를 확인하지 못할 때 {#update-not-checked}

릴리스 파일에 서명하는 서비스인 Sigstore는 이따금 키와 형식을 바꿉니다. 그 전에 나온 Local Eml은 새 서명을 읽지 못합니다. 이때 앱은 버전이 오래되어 업데이트를 확인할 수 없다고 알리고 아무것도 설치하지 않습니다. 쓰던 버전은 그대로 잘 동작합니다.

이럴 때는 [설치 스크립트](#install-script)나 [패키지 관리자](#package-managers)로 한 번만 업데이트하세요. 새 버전은 다시 서명을 확인할 수 있습니다.

설치 스크립트는 파일을 `SHA256SUMS`와 대조하지만 서명은 확인하지 않습니다. 서명부터 확인하려면 [릴리스 페이지](https://github.com/hwhang0917/local-eml/releases/latest)에서 파일을 내려받아 [내려받은 파일 확인하기](#checking-a-download)의 `gh` 명령을 실행하세요.

메시지에 업데이트가 **공식 빌드로 확인되지 않았다**(could not be verified as an official build)고 나오면 그 버전을 다른 방법으로도 설치하지 말고 [비공개로 알려 주세요](https://github.com/hwhang0917/local-eml/security).

## 내려받은 파일 확인하기 {#checking-a-download}

내려받은 파일이 정말 이 프로젝트의 릴리스 과정에서 만들어졌는지 확인할 수 있습니다. 릴리스 파일마다 [빌드 출처 증명(attestation)](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations)이 붙어 있어서 GitHub CLI로 검사하면 됩니다.

```bash
gh attestation verify local-eml-linux-amd64 --repo hwhang0917/local-eml
```

릴리스마다 모든 파일의 체크섬을 적은 `SHA256SUMS` 파일도 들어 있습니다.

앱 안의 업데이트도 같은 증명 확인을 스스로 합니다. 업데이트를 내려받기 전에 그 파일의 서명된 증명을 받아, 이 프로젝트의 릴리스 워크플로가 바로 그 버전으로 빌드한 파일일 때만 설치합니다. 확인에 실패하면 아무것도 설치하지 않습니다.

Linux와 Windows용 프로그램은 `.zip`으로도 받을 수 있습니다(예: `local-eml-windows-amd64.zip`). 프로그램과 함께 라이선스(`LICENSE.txt`), 포함된 오픈소스 구성 요소의 라이선스(`THIRD_PARTY_NOTICES.txt`), 그 버전의 소스 코드 링크가 담긴 `README.txt`가 들어 있습니다. 다른 사람에게 Local Eml을 전달할 때는 이 파일을 쓰세요. macOS 앱은 같은 파일을 **Local Eml.app/Contents/Resources** 안에 담고 있고, 어떤 사본이든 `local-eml license`로 출력할 수 있습니다.

## 삭제

AI 에이전트를 연결해 두었다면 먼저 [에이전트에서 Local Eml을 지우세요](./ai-agents#disconnecting-an-agent). 따로 지우라고 하지 않는 한 메일은 남겨 둡니다.

**설치 스크립트로 설치했다면:**

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh
```

```powershell
# Windows
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1 | iex
```

메일과 설정까지 모두 지우려면 `--purge`를 붙이세요. Linux와 macOS는 `… | sh -s -- --purge`, Windows는 `& ([scriptblock]::Create((irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1))) -Purge`입니다.

**패키지 관리자로 설치했다면:** 백그라운드 서비스를 설정했다면 `local-eml uninstall`을 먼저 실행하고 패키지를 지우세요. `brew uninstall local-eml`, `scoop uninstall local-eml`, `winget uninstall hwhang0917.LocalEml`, `sudo pacman -R local-eml-bin`, `sudo apt remove local-eml`, `sudo dnf remove local-eml` 중 해당하는 것을 쓰면 됩니다.
