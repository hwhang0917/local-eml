# Local Eml

[English](README.md) · [한국어](README_ko.md) · [日本語](README_ja.md) · [简体中文](README_zh.md) · **[文档](https://local-eml.runfridge.dev/docs/zh/)** · **[试用演示](https://local-eml.runfridge.dev/demo/)** · **[网页版（测试版）](https://local-eml.runfridge.dev/app/)**

[![CI](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml/badge.svg)](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fhwhang0917%2Flocal-eml%2Fbadges%2Fcoverage.json)](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml?query=branch%3Amain)
[![Release](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml/badge.svg)](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)
[![Downloads](https://img.shields.io/github/downloads/hwhang0917/local-eml/total)](https://github.com/hwhang0917/local-eml/releases)

**无需 Outlook，无需联网，打开并搜索旧的 Outlook `.pst`、Gmail 和 `.eml` 邮件。**

Local Eml 是一款免费的桌面应用，把分散的旧邮件集中到你自己电脑上的一个存档里。即使原来的邮件软件早已不在，多年以后也能找到并阅读。

- **中文可以用拼音搜。** 输入 `bj` 就能找到 北京。日文可以按读音（`tokyo` 找到 東京），韩文可以按初声（`ㅎㄱ` 找到 한국），普通的全文搜索当然也可以。
- **只读设计。** 它绝不修改你的邮箱。IMAP 导入只读取，每次构建都会运行测试，只要发出任何写入命令就会失败（[如何验证](https://local-eml.runfridge.dev/docs/zh/read-only)）。
- **免费开源。** GPL-3.0。无需账号，没有付费版，不收集使用数据。

![Local Eml 邮件库](docs/intro/img/zh-CN/library.webp)

它是存档工具，不是邮件客户端：你不能用它撰写、发送或回复邮件。如果邮箱满了，你可以把旧邮件复制出来，以普通的 `.eml` 文件保存，以后仍然能找到它们。它只能在桌面电脑上运行，并且只有你自己的电脑可以连接到它。

**无需安装即可试用。** 下面两种方式都在浏览器中运行真正的应用。它们需要较新版本的 Chrome 或 Edge，下载量约 30 MB，并且不会上传任何内容。

- [在线演示](https://local-eml.runfridge.dev/demo/)自带一个示例邮箱，也可以打开你自己的文件。关闭标签页后一切都会重置。
- [网页版（测试版）](https://local-eml.runfridge.dev/app/)会把你的邮件保留在那台电脑的那个浏览器中，下次访问时仍然在（换一个浏览器或电脑则从空白开始）。浏览器仍有可能删除它们（例如当你清除浏览数据时），所以请保留一份副本，不能丢失的邮件请使用下载版应用。

## 你可以做什么

- **从任何地方导入邮件。** `.eml` 文件、文件夹、`.zip`、`.mbox`（Google Takeout、Thunderbird）或 Outlook 的 `.pst`，也可以从 IMAP 账户（Outlook.com 和 Microsoft 365 只需使用 Microsoft 登录）或 S3 存储桶（AWS，或 MinIO、Cloudflare R2、Backblaze B2 等兼容 S3 的服务）拉取邮件。你的邮件绝不会离开你的电脑，除非你自己选择让 AI 智能体读取。
- **一次搜索所有邮件。** 发件人、收件人、主题、正文和附件名，并支持 `from:alice`、`has:attachment`、`after:2019` 等筛选条件。中文、日文和韩文开箱即用，还可以按读音查找：中文用拼音（`bj` 能找到 北京），日文用读音（`tokyo` 能找到 東京，需另外下载词典），韩文用初声（`ㅎㄱ` 能找到 한국）。常用的搜索可以保存下来。
- **喜欢的话，按文件夹浏览。** 文件夹视图把账户和文件夹放在左侧，文件夹中的邮件放在中间，打开的邮件放在右侧，就像桌面邮件应用一样。文件夹与邮件的来源保持一致：你导入的 IMAP 文件夹，或 `.pst`、`.mbox`、`.zip` 内部的文件夹。
- **读旧邮件，不惊动任何人。** 很多邮件里藏着一张看不见的图片，你一打开就会告诉发件人，而且多年后依然有效。Local Eml 默认屏蔽远程图片，也不会加载远程样式、字体或脚本，所以即使是多年前的邮件，追踪器也毫无反应。邮件里自带的图片照常显示，其余图片可以在需要时再加载。
- **安全地阅读。** HTML 邮件在受限的框架中打开，链接会显示真正的去向，看起来像钓鱼的邮件会带有警告。Hangul（HWP、HWPX）、Word、Excel 和 PowerPoint 附件可以直接在应用中打开，源代码和 Markdown 文件以排版后的效果显示，不用解压就能看到 zip 里有什么。你还可以把任何邮件下载为原始的 `.eml` 文件。
- **找到任何附件。** 附件页面列出每封邮件中的每个文件，所以你可以按名称、类型、发件人或日期找到那个 PDF，而不必记得它是随哪封邮件来的。文件名搜索也会查找 zip 附件内部。
- **看看你都和谁通信。** 联系人页面列出归档中的每一个人，邮件最多的排在最前。每个人的页面显示你们的会话、对方发来的文件以及你们何时联系过，在搜索中用 `with:`、`from:me` 或 `to:me` 也能找到同样的邮件。
- **跟上新邮件。** 为已保存的 IMAP 或 Outlook 账户开启后台同步后，在支持 IMAP IDLE 的服务器上，新邮件几秒内就会到达，还可以选择显示桌面通知。密码或 Microsoft 登录信息会加密保存，其密钥存放在系统的钥匙串中（凭据管理器、钥匙串或 Linux Secret Service），没有钥匙串时则存放在私有文件中。
- **整理。** 把邮件归入颜色分类，包括你自己创建的分类。选中多封邮件（按住 Shift 点击可选中连续的一段）即可为它们分类、标为已读或未读，或删除，也可以在阅读时删除单封邮件。可以打印整封邮件，或存为 PDF。“设置 → 重复邮件”会找出你导入了两次的邮件并保留一份。
- **了解你有什么。** 统计页面用图表展示邮件数量随时间的变化、邮件到达的时间、谁发得最多，以及什么占用了空间。
- **随时带走。** 把所有内容导出为一个 `.zip`，或上传到 AWS S3 或兼容 S3 的服务。如果只想交出部分邮件，可以把某次搜索的结果或你的选择导出为 `.eml` 文件、一个 `.mbox` 或一份 PDF。
- **问问 AI 智能体。** 如果你愿意，Claude 或其他支持 MCP 的智能体可以替你搜索和阅读归档，并且是只读的。在你开启之前它是关闭的，邮件中发现的密码和密钥会在智能体看到之前被遮蔽。
- **备份。** 自动备份会每天或每周把新邮件复制到外置硬盘、NAS 或同步的云端文件夹中，需要的话还可以用密码短语加密（[age](https://age-encryption.org) 格式，所以即使没有 Local Eml 也能打开备份）。
- **保持离线。** 没有账号，没有分析统计，没有遥测。应用只会为 IMAP、S3、检查更新和你选择加载的远程图片联网，并且[每一个连接都列了出来](https://local-eml.runfridge.dev/docs/zh/network)。离线模式，或用 `--offline` 启动，会把它们全部拦截。

应用有浅色和深色主题（或跟随电脑设置）。打开色觉模式后，靠颜色区分的地方会加上字母和花纹；还可以选择文字大小、易读字体（Atkinson Hyperlegible 或 OpenDyslexic）和更宽的间距。详见 [`ACCESSIBILITY.md`](ACCESSIBILITY.md)。应用和文档提供简体中文、英文、韩文和日文版本。

## 性能

在一台配置普通的 4 核云虚拟机上，用生成的英文、韩文、中文和日文邮件及真实附件测得：

| | 1 万封邮件 | 10 万封邮件 |
|---|---|---|
| 浏览 / 翻页 | 约 1 毫秒 | 约 1 毫秒 |
| 搜索一个词 | 约 5–30 毫秒 | 约 50–290 毫秒 |
| 中文或日文词 | 约 7–20 毫秒 | 约 55–140 毫秒 |
| 韩文初声、拼音或日文读音 | 约 15–25 毫秒 | 约 160–270 毫秒 |
| 附件页面 | 约 5–30 毫秒 | 约 50–230 毫秒 |
| 导入时的内存 | 约 225 MB | 约 280 MB |

无论邮件库多大，回到某次搜索或翻到下一页都只需约 1 毫秒。导入 1 万封带实际大小附件的邮件（3.5 GB）约需 1 分钟，邮件库占用的空间约等于邮件本身加一个小索引。全部测量数据见[性能](https://local-eml.runfridge.dev/docs/zh/performance)页面，也可以用 `make bench`（Docker）自己测量。

## 安装

**下载后双击。** 获取适合你系统的文件并打开。Local Eml 会在自己的窗口中打开，关闭窗口时退出。没有安装程序，也不需要账号。

- Windows：[`local-eml-windows-amd64.exe`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-amd64.exe)
- macOS：[`local-eml-darwin-arm64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-arm64.app.zip)（Apple 芯片）或 [`-amd64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-amd64.app.zip)（Intel）
- Linux 和其他构建：[最新版本](https://github.com/hwhang0917/local-eml/releases/latest)

第一次打开时，Windows 和 macOS 会发出警告。[安装指南](https://local-eml.runfridge.dev/docs/zh/install#download-and-double-click)说明了如何继续。

**在后台运行。** 一条命令即可把 Local Eml 安装为服务，随电脑启动，并持续收取新的 IMAP 邮件：

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

然后前往 <http://localhost:7878>。第一次打开时，页面会要求输入会话令牌，并显示用来输出令牌的命令。

**或者使用你的包管理器**，然后运行 `local-eml install` 让它在后台启动：

| 系统 | 命令 |
|---|---|
| macOS、Linux | `brew install hwhang0917/tap/local-eml` |
| Windows（Scoop） | `scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket`<br>`scoop install hwhang0917/local-eml` |
| Windows（winget） | `winget install hwhang0917.LocalEml` |
| Arch Linux | `yay -S local-eml-bin` |
| Debian、Ubuntu、Fedora | [发布页面](https://github.com/hwhang0917/local-eml/releases/latest)上的 `.deb` 和 `.rpm` |

**也可以让 AI 智能体帮你安装。** 把下面这句话粘贴给 Claude Code、Codex 等能运行命令的 AI 智能体。它在改动任何东西之前，会先问你想用哪种方式安装（双击运行、后台服务或包管理器）：

```text
阅读 https://local-eml.runfridge.dev/SKILL.md ，然后在这台电脑上安装 Local Eml。
```

[安装指南](https://local-eml.runfridge.dev/docs/zh/install)涵盖了端口、更新、校验下载的文件和卸载。

## 文档

操作指南：

- [打开 .eml 文件](https://local-eml.runfridge.dev/docs/zh/how-to/open-eml-files)
- [查看 Google 导出的 .mbox](https://local-eml.runfridge.dev/docs/zh/how-to/takeout-mbox)
- [不用 Outlook 打开 .pst](https://local-eml.runfridge.dev/docs/zh/how-to/pst-without-outlook)
- [释放 Gmail 存储空间](https://local-eml.runfridge.dev/docs/zh/how-to/free-up-gmail)

[完整文档](https://local-eml.runfridge.dev/docs/zh/)还介绍了[导入](https://local-eml.runfridge.dev/docs/zh/import)、[导出与备份](https://local-eml.runfridge.dev/docs/zh/backup)、[搜索](https://local-eml.runfridge.dev/docs/zh/search)（包括用拼音查找中文）、[浏览附件](https://local-eml.runfridge.dev/docs/zh/attachments)、[联系人](https://local-eml.runfridge.dev/docs/zh/contacts)、[邮件库统计](https://local-eml.runfridge.dev/docs/zh/stats)、[接收新邮件](https://local-eml.runfridge.dev/docs/zh/sync)、[垃圾邮件与钓鱼警告](https://local-eml.runfridge.dev/docs/zh/spam-phishing)、[通过 MCP 连接 AI 智能体](https://local-eml.runfridge.dev/docs/zh/ai-agents)、[数据存放在哪里](https://local-eml.runfridge.dev/docs/zh/privacy)、[设置](https://local-eml.runfridge.dev/docs/zh/settings)、[命令行](https://local-eml.runfridge.dev/docs/zh/cli)和[故障排除](https://local-eml.runfridge.dev/docs/zh/troubleshooting)。

## 参与贡献

[`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) 说明了如何从源代码构建和运行。在提交 issue 或拉取请求之前，请先阅读 [`CONTRIBUTING.md`](CONTRIBUTING.md)。无障碍目标、已知限制以及如何报告障碍，请看 [`ACCESSIBILITY.md`](ACCESSIBILITY.md)（英文）。Local Eml 所用库的许可证列在应用的**设置 → 关于**中。

## 许可证

[GNU 通用公共许可证 v3.0](LICENSE)
