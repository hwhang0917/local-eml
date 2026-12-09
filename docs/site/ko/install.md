# 설치

Local Eml은 실행 파일 하나로 되어 있습니다. 실행하는 방법은 세 가지입니다.

| | 더블클릭 | 백그라운드 서비스 | 패키지 관리자 |
|---|---|---|---|
| 터미널 사용 | 필요 없음 | 설치할 때 한 번 | 설치할 때 한 번 |
| 컴퓨터를 켜면 자동 실행 | 아니요 | 예 | `local-eml install`을 실행하면 예 |
| 새 IMAP 메일 받기 | 창이 열려 있을 때만 | 항상 | `local-eml install` 후에는 항상 |

잘 모르겠다면 첫 번째 방법을 쓰세요.

## 내려받아 더블클릭하기

[최신 릴리스](https://github.com/hwhang0917/local-eml/releases/latest)에서 운영체제에 맞는 파일을 내려받아 여세요. Local Eml이 전용 브라우저 창으로 열립니다. 창을 닫으면 몇 분 뒤에 프로그램도 꺼지고, 백그라운드에 남는 것은 없습니다.

**Windows:** `local-eml-windows-amd64.exe`를 받으세요. ARM 노트북이라면 `-arm64`입니다. 처음 열 때 **"Windows의 PC 보호"** 창이 뜰 수 있습니다. 아직 많이 쓰이지 않은 새 프로그램이면 어떤 것이든 뜨는 창입니다. **추가 정보**를 누르고 **실행**을 누르세요.

**macOS:** Apple 실리콘 Mac은 `local-eml-darwin-arm64.app.zip`, Intel Mac은 `local-eml-darwin-amd64.app.zip`을 받으세요. 압축을 풀고 **Local Eml**을 더블클릭합니다. App Store에서 받은 앱이 아니고 Apple의 공증도 받지 않았기 때문에, 개발자를 확인할 수 없다는 메시지가 뜹니다. **시스템 설정 → 개인정보 보호 및 보안**을 열고 아래로 내려 Local Eml 관련 메시지에서 **그래도 열기**를 누른 다음, 앱을 다시 여세요. macOS 14 이하에서는 앱을 오른쪽 클릭하고 **열기**를 고르면 됩니다.

**Linux:** `local-eml-linux-amd64` 또는 `-arm64`를 받아 `chmod +x`로 실행 권한을 준 뒤 실행하세요. 기본 브라우저에서 열립니다.

이 방법으로 쓰면 새 메일은 창이 열려 있을 때만 받아 옵니다. 백그라운드 서비스가 이미 실행 중이라면, 더블클릭했을 때 프로그램을 하나 더 띄우지 않고 서비스 화면을 엽니다.

열 때마다 빈 상태로 시작하고 아무것도 남기지 않으려면 [임시 세션](./privacy#임시-세션)을 참고하세요.

## 백그라운드 서비스 (Linux, macOS, Windows)

**Linux / macOS**

```bash
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

설치 스크립트가 최신 릴리스를 내려받아 파일이 손상되거나 바뀌지 않았는지 확인하고, 컴퓨터를 켤 때 자동으로 실행되도록 등록합니다. 설치가 끝나면 <http://localhost:7878>에 접속하세요. 처음에는 세션 토큰을 입력하라고 나옵니다. 화면에 받는 방법이 순서대로 나와 있습니다. 명령 프롬프트(Windows)나 터미널(macOS)을 열고, **복사** 버튼으로 복사한 명령을 붙여 넣고 Enter를 누른 다음, 출력된 토큰을 화면에 붙여 넣으세요. 실행 파일을 더블클릭해도 되는데, 이때는 자동으로 로그인됩니다. 토큰이 왜 필요한지는 [세션 토큰](./settings-cli#세션-토큰)에 설명해 두었습니다.

7878이 아닌 다른 포트를 쓰려면 스크립트를 실행하기 전에 `LOCAL_EML_PORT`를 지정하세요. 예를 들어 `LOCAL_EML_PORT=9000 curl … | sh`, PowerShell에서는 `$env:LOCAL_EML_PORT=9000`입니다. 어떤 포트를 쓰든 내 컴퓨터에서만 접속할 수 있습니다.

## 패키지 관리자 {#package-managers}

아래 방법은 모두 프로그램을 설치하고 `local-eml` 명령을 쓸 수 있게 해 줍니다. 업데이트는 패키지 관리자가 맡기 때문에, 이렇게 설치하면 앱 안의 업데이트 기능은 꺼집니다. 컴퓨터를 켤 때 함께 실행되고 IMAP 메일을 계속 받게 하려면, 설치한 뒤 `local-eml install`을 한 번 실행하세요.

**macOS, Linux: Homebrew**

```bash
brew install hwhang0917/tap/local-eml
```

**Windows: Scoop**

```powershell
scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket
scoop install hwhang0917/local-eml
```

Scoop은 시작 메뉴에도 Local Eml을 추가합니다. Windows는 실행 중인 프로그램을 바꿀 수 없으므로, `scoop update` 전에 Local Eml을 종료하세요.

**Windows: winget**

```powershell
winget install hwhang0917.LocalEml
```

::: info
winget 등록은 아직 심사 중입니다. 승인되기 전까지는 Scoop이나 위의 방법을 쓰세요.
:::

**Arch Linux, Manjaro: AUR**

```bash
yay -S local-eml-bin
```

다른 AUR 도우미를 써도 되고, `https://aur.archlinux.org/local-eml-bin.git`을 클론해서 `makepkg -si`를 실행해도 됩니다.

**Debian, Ubuntu, Linux Mint: .deb**

```bash
curl -fLO https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.deb
sudo apt install ./local-eml-linux-amd64.deb
```

**Fedora, RHEL: .rpm**

```bash
sudo dnf install https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.rpm
```

openSUSE에서는 같은 링크로 `sudo zypper install`을 실행하세요. ARM 컴퓨터라면 `amd64`를 `arm64`로 바꾸세요. .deb와 .rpm 파일은 패키지 저장소가 아니라 릴리스 페이지에서 받기 때문에 `apt upgrade`나 `dnf upgrade`로는 새 버전이 잡히지 않습니다. 업데이트하려면 같은 명령을 다시 실행하세요. 두 방법 모두 프로그램 메뉴에도 Local Eml을 추가합니다.

::: info
.deb와 .rpm 파일은 0.19.0 버전부터 제공됩니다.
:::

## 설치 없이 브라우저에서 쓰기

브라우저 탭 안에서 실제 앱을 실행하는 버전이 두 가지 있습니다. 둘 다 컴퓨터의 최신 Chrome이나 Edge가 필요하고, 약 30MB를 내려받으며, 아무것도 업로드하지 않습니다.

| | [데모](https://hwhang0917.github.io/local-eml/demo/) | [웹 버전(베타)](https://hwhang0917.github.io/local-eml/app/) |
|---|---|---|
| 시작 | 예시 메일함 또는 내 파일 | 내 파일 |
| 탭을 닫으면 | 모두 사라집니다 | 이 컴퓨터의 이 브라우저에서 다시 열면 메일이 남아 있습니다 |
| 다른 브라우저나 컴퓨터에서 | | 빈 상태로 시작합니다. 동기화되지 않습니다 |
| IMAP, S3, 백업, 업데이트, AI 에이전트 | 쓸 수 없음 | 쓸 수 없음 |

웹 버전은 메일을 직접 관리하는 파일이 아니라 브라우저의 저장 공간에 보관합니다. 인터넷 사용 기록을 지우거나, 시크릿 창을 쓰거나, 디스크 공간이 부족하거나, (Safari에서) 7일 동안 페이지를 열지 않으면 브라우저가 지울 수 있습니다. 가끔 사본을 내보내 두고, 잃으면 안 되는 메일은 내려받은 앱을 사용하세요. 웹 버전의 라이브러리를 내려받은 앱으로 옮기는 방법은 [자주 묻는 질문](/ko/faq#web-to-desktop)을 보세요.

## 업데이트

- 백그라운드 서비스: **설정 → 정보**에서 업데이트를 확인하고 설치하면 됩니다. 서비스는 알아서 다시 시작됩니다.
- 더블클릭: 릴리스 페이지에서 새 파일을 받아 기존 파일 대신 쓰세요.
- Homebrew: `brew upgrade local-eml`
- Scoop: `scoop update local-eml`
- winget: `winget upgrade hwhang0917.LocalEml`
- AUR: AUR 도우미로 업데이트하세요(예: `yay -Syu`).
- .deb, .rpm: 설치 명령을 다시 실행하세요.

`local-eml install`도 실행해 두었다면, 패키지 관리자로 업데이트한 뒤 `local-eml install`을 다시 실행해 서비스가 새 버전으로 돌게 하세요.

## 내려받은 파일 확인하기

내려받은 파일이 정말 이 프로젝트의 릴리스 과정에서 만들어졌는지 확인할 수 있습니다. 릴리스 파일마다 [빌드 출처 증명(attestation)](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations)이 붙어 있어서, GitHub CLI로 검사하면 됩니다.

```bash
gh attestation verify local-eml-linux-amd64 --repo hwhang0917/local-eml
```

릴리스마다 모든 파일의 체크섬을 적은 `SHA256SUMS` 파일도 들어 있습니다.

## 삭제

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh

# Windows
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1 | iex
```

AI 에이전트를 연결해 두었다면 먼저 [에이전트에서 Local Eml을 지우세요](./ai-agents#disconnecting-an-agent).

패키지 관리자로 설치했다면, 백그라운드 서비스를 설정한 경우 `local-eml uninstall`로 먼저 지우고, 설치할 때와 같은 방법으로 프로그램을 지우세요. `brew uninstall local-eml`, `scoop uninstall local-eml`, `winget uninstall hwhang0917.LocalEml`, `sudo pacman -R local-eml-bin`, `sudo apt remove local-eml`, `sudo dnf remove local-eml` 중 해당하는 것을 쓰면 됩니다. 메일은 그대로 남습니다. 그 밖의 경우에는 위의 스크립트를 쓰세요.

프로그램과 서비스만 지우고 메일은 그대로 남겨 둡니다. 메일과 설정까지 모두 지우려면 아래 명령을 쓰세요.

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh -s -- --purge
```

```powershell
# Windows
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1))) -Purge
```
