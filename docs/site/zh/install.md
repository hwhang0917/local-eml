# 安装

运行 Local Eml 有两种方式：

- **[下载后双击](#download-and-double-click)。** 无需安装。窗口开着时 Local Eml 就在运行。在 Windows 和 macOS 上这是最简单的选择。
- **[在后台运行](#background-service)。** 它随电脑启动，持续收取新的 IMAP 邮件，并且始终可以通过 <http://localhost:7878> 访问。使用安装脚本或你的包管理器。

如果拿不准，就从第一种开始。以后可以随时切换，你的邮件会留在原处。

## 下载后双击 {#download-and-double-click}

**Windows：** 下载 [`local-eml-windows-amd64.exe`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-amd64.exe) 并双击。（ARM 笔记本请使用 [`-arm64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-arm64.exe)。）第一次运行时，Windows 可能会提示 **“Windows 已保护你的电脑”**，对于使用人数还不多的新程序，它都会这样提示。点击**更多信息**，然后点击**仍要运行**。

**macOS：** Apple 芯片请下载 [`local-eml-darwin-arm64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-arm64.app.zip)，Intel 请下载 [`local-eml-darwin-amd64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-amd64.app.zip)。解压后双击 **Local Eml**。这个应用没有经过 Apple 公证，所以 macOS 会提示无法验证开发者。打开**系统设置 → 隐私与安全性**，点击 Local Eml 相关提示旁边的**仍要打开**，然后再次打开应用。（在 macOS 14 或更早版本上，右键点击应用并选择**打开**。）

**Linux：** 下载 [`local-eml-linux-amd64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64)（或 [`-arm64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-arm64)），用 `chmod +x` 赋予可执行权限，然后运行。

Local Eml 会在自己的窗口中打开。关闭窗口它就会退出，不会留下任何后台进程。在它已经打开时再次双击，会把那个窗口带到前台，而不是再启动一份。托盘图标提供**打开 Local Eml** 和**退出**。

窗口需要系统的 Web 视图：Windows 上是 WebView2 运行时（Windows 11 自带，Windows 10 上随 Edge 安装），macOS 上不需要额外的东西，Linux 上是 GTK 4 和 WebKitGTK 6.0（Debian 12 / Ubuntu 24.04 或更新版本上的 `libgtk-4-1` 和 `libwebkitgtk-6.0-4`）。如果缺少这些组件，Local Eml 会改为在 Chrome 或 Edge 窗口中打开，并在你关闭窗口约 15 秒后退出。设置 `LOCAL_EML_WINDOW=browser` 可以始终使用浏览器窗口。如果后台服务已经在运行，双击会打开一个连到它的窗口，而不是再启动一份。如果想每次都从空白开始、不留下任何东西，请参阅[临时会话](./privacy#temporary-sessions)。

## 在后台运行 {#background-service}

### 安装脚本（推荐） {#install-script}

一条命令即可下载最新版本、检查它没有被篡改，并让 Local Eml 随电脑启动。

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

然后打开 <http://localhost:7878>。第一次打开时，页面会要求输入会话令牌，并显示用来输出令牌的命令。把这条命令复制到终端（或命令提示符）中运行，再把令牌粘贴回来。为什么需要它，请参阅[会话令牌](./cli#session-token)。

如果要使用其他端口，请先设置 `LOCAL_EML_PORT`：`LOCAL_EML_PORT=9000 curl … | sh`，或在 PowerShell 中使用 `$env:LOCAL_EML_PORT=9000`。无论用哪个端口，都只有你自己的电脑可以连接。

### 包管理器 {#package-managers}

如果你更愿意用包管理器安装，它还会替你处理更新：

| 系统 | 命令 |
|---|---|
| macOS、Linux（Homebrew） | `brew install hwhang0917/tap/local-eml` |
| Windows（Scoop） | `scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket`<br>`scoop install hwhang0917/local-eml` |
| Windows（winget） | `winget install hwhang0917.LocalEml` |
| Arch Linux、Manjaro（AUR） | `yay -S local-eml-bin` |
| Debian、Ubuntu、Fedora¹ | 下载 .deb 或 .rpm，见下文 |

在 Debian 和 Ubuntu 上：

```bash
curl -fLO https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.deb
sudo apt install ./local-eml-linux-amd64.deb
```

在 Fedora 和 RHEL 上：

```bash
sudo dnf install https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.rpm
```

然后运行一次下面的命令，让它随电脑启动：

```bash
local-eml install
```

¹ 在 ARM 上，请把 `amd64` 换成 `arm64`。在 openSUSE 上，请用 `sudo zypper install` 加上 .rpm 链接。

## 让 AI 智能体安装 {#ask-your-agent}

如果你在用能在电脑上运行命令的 AI 智能体，例如 Claude Code 或 Codex，把下面这句话粘贴给它：

```text
阅读 https://local-eml.runfridge.dev/SKILL.md ，然后在这台电脑上安装 Local Eml。
```

智能体会阅读[写给智能体的安装说明](https://local-eml.runfridge.dev/SKILL.md)，并查看你的电脑环境。在改动任何东西之前，它会先问你想用上面哪种方式：下载后双击、后台服务，还是包管理器。它只使用本页上的命令。

## 不安装，直接在浏览器中使用 {#browser}

[演示和网页版](./web-version)在 Chrome 或 Edge 标签页中运行真正的应用，无需安装任何东西。它们无法使用 IMAP、S3、备份或 AI 智能体。

## 更新 {#updating}

| 安装方式 | 更新方法 |
|---|---|
| 安装脚本 | **设置 → 关于 → 检查更新**。服务会自动重启。 |
| 双击运行 | 下载新文件，用它替换旧文件。 |
| Homebrew | `brew upgrade local-eml` |
| Scoop | 退出 Local Eml，然后运行 `scoop update local-eml` |
| winget | `winget upgrade hwhang0917.LocalEml` |
| AUR | 你的 AUR 助手，例如 `yay -Syu` |
| .deb / .rpm | 再次运行安装命令 |

对于通过包管理器安装的副本，应用内的更新功能是关闭的，并会告诉你该用哪条命令。如果你还运行过 `local-eml install`，更新后请再运行一次，让服务使用新版本。

### 应用无法校验更新时 {#update-not-checked}

为发布文件签名的服务 Sigstore 偶尔会更换密钥和格式。在此之前发布的 Local Eml 读不懂新的签名。这时应用会提示版本太旧、无法校验更新，并且不会安装任何东西。你现有的版本可以继续正常使用。

遇到这种情况，请用[安装脚本](#install-script)或[包管理器](#package-managers)更新一次。新版本又能校验签名了。

安装脚本会把文件与 `SHA256SUMS` 核对，但不校验签名。如果想先校验签名，请从[发布页面](https://github.com/hwhang0917/local-eml/releases/latest)下载文件，再运行[校验下载的文件](#checking-a-download)中的 `gh` 命令。

如果提示说更新**无法确认为官方构建**（could not be verified as an official build），请不要用其他方式安装该版本，并[私下报告](https://github.com/hwhang0917/local-eml/security)。

## 校验下载的文件 {#checking-a-download}

你可以确认某个文件确实出自本项目的发布流程。每个发布文件都带有[构建来源证明](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations)，可以用 GitHub CLI 检查：

```bash
gh attestation verify local-eml-linux-amd64 --repo hwhang0917/local-eml
```

每个版本还包含一个 `SHA256SUMS` 文件，列出其中所有文件的校验和。

应用内更新会自动做同样的证明检查。下载更新之前，它会获取该文件的签名证明，只有确认是本项目的发布工作流为该版本构建的文件时才会安装。检查失败时不会安装任何东西。

对于 Linux 和 Windows，每个程序还有一个 `.zip`（例如 `local-eml-windows-amd64.zip`），其中除了程序本身，还有它的许可证（`LICENSE.txt`）、所含开源组件的许可证（`THIRD_PARTY_NOTICES.txt`），以及一个链接到该版本源代码的 `README.txt`。把 Local Eml 转交给别人时请使用它。macOS 应用把同样的文件放在 **Local Eml.app/Contents/Resources** 中，任何副本都可以用 `local-eml license` 把它们打印出来。

## 卸载 {#uninstall}

如果你连接过 AI 智能体，请先[从它们那里移除 Local Eml](./ai-agents#disconnecting-an-agent)。卸载会保留你的邮件，除非你要求删除。

**通过安装脚本安装的：**

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh
```

```powershell
# Windows
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1 | iex
```

如果还要删除邮件和设置，请加上 `--purge`：在 Linux 和 macOS 上是 `… | sh -s -- --purge`，在 Windows 上是 `& ([scriptblock]::Create((irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1))) -Purge`。

**通过包管理器安装的：** 如果设置过后台服务，请运行 `local-eml uninstall`。然后移除软件包：`brew uninstall local-eml`、`scoop uninstall local-eml`、`winget uninstall hwhang0917.LocalEml`、`sudo pacman -R local-eml-bin`、`sudo apt remove local-eml` 或 `sudo dnf remove local-eml`。
