# 故障排除

## 红色横幅提示服务器没有响应 {#a-red-banner-says-the-server-isn-t-responding}

页面还开着，但它背后的程序已经停止。如果你安装了后台服务，请重启它：

```bash
# Linux
systemctl --user restart local-eml
# macOS
launchctl kickstart -k gui/$(id -u)/local-eml
```

在 Windows 上，请注销后重新登录：Local Eml 会在你登录时启动，因此不在**服务**列表中。如果你使用的是双击运行的版本，重新打开程序即可。

## 页面显示“请在电脑上打开 Local Eml” {#the-page-says-open-local-eml-on-a-computer}

Local Eml 在手机和平板上会显示这条提示。它是桌面应用：请在 PC 或 Mac 的浏览器中打开。任意大小的桌面窗口都可以。

## 端口 7878 已被占用 {#port-7878-is-already-in-use}

Local Eml 会自行换到下一个空闲端口（7879，然后是 7880，依此类推），日志中会写明它选了哪一个。双击程序仍然能在那里找到它。如果另一份 Local Eml 已经占用了该端口，就不会再启动第二份。

如果想保持固定的地址，请在运行安装脚本之前设置 `LOCAL_EML_PORT`，用其他端口重新安装（参阅[安装](./install#background-service)）。如果你自己启动服务器，请使用 `local-eml serve --port 9000`。以这种方式选定的端口不会被更改：如果它已被占用，服务器会报错并停止。

## 双击打开的是服务，而不是新窗口 {#double-clicking-opens-the-service-instead-of-a-new-window}

这是有意为之。后台服务运行时，双击会打开一个连到它的窗口，而不是再启动一份。如果你想要一个不触碰服务邮件库的独立会话，请使用[临时会话](./privacy#temporary-sessions)。

## 更新程序提示使用 winget、Scoop、Homebrew 或你的包管理器 {#the-updater-says-to-use-winget-scoop-homebrew-or-your-package-manager}

这一份是你用包管理器安装的，所以由该包管理器负责更新。提示信息中会给出命令，例如：

```bash
winget upgrade hwhang0917.LocalEml   # winget
scoop update local-eml               # Scoop
brew upgrade local-eml               # Homebrew
```

对于 .deb 或 .rpm，请再次运行[安装命令](./install#package-managers)。对于 AUR，请使用你的 AUR 助手。

## 正常的邮件显示了钓鱼警告 {#a-normal-message-shows-a-phishing-warning}

这些检查不可能每次都对。在横幅上选择**非垃圾邮件**可以隐藏该邮件的警告，或在**设置 → 垃圾邮件与钓鱼**中关闭警告。参阅[垃圾邮件与钓鱼](./spam-phishing)。

## 新邮件通知不弹出 {#new-mail-notifications-don-t-pop-up}

首先检查同步设置下的**有新邮件时通知我**是否已勾选，以及 Local Eml 是否在浏览器标签页中打开。这项功能不需要网站使用 HTTPS：浏览器把 `http://localhost` 视为安全来源，所以通知在 `http://localhost:7878` 上可以正常工作。

如果选项已开启却什么都不弹出，通常是操作系统拦下了通知。点击选项旁边的 **(?)** 可以在应用中查看这些步骤，并可用那里的**发送测试通知**检查你的设置。该设置在浏览器的名称下（Google Chrome、Microsoft Edge、Safari、Firefox），而不是 Local Eml，因为通知是由浏览器显示的。

**Windows**

1. 打开**设置 → 系统 → 通知**，关闭**请勿打扰**。
2. 在同一页面中，打开**自动打开请勿打扰**，取消不需要的规则，例如*复制显示器时*、*玩游戏时*或*以全屏模式使用应用时*。
3. 在**来自应用和其他发送者的通知**下点击你的浏览器，开启**显示通知横幅**。如果通知出现在列表中（Windows 键 + N）却从不在角落弹出，通常就是这个原因。

**macOS**

1. 打开**系统设置 → 通知**，选择你的浏览器，开启**允许通知**。Chrome 可能显示为 *Google Chrome Helper (Alerts)*。
2. 在同一界面中，将提醒样式设为**横幅**或**提醒**。设为**无**时，通知只会收进通知中心。
3. 如果菜单栏中有专注模式图标（月亮），通知会被拦下。请在控制中心关闭专注模式，或在**系统设置 → 专注模式**中将浏览器添加到允许的应用。

在 Linux 上，请检查桌面环境的“请勿打扰”设置，以及它针对你的浏览器的通知设置。

## S3 导入失败并提示“not found: check the region and bucket name” {#an-s3-import-fails-with-not-found-check-the-region-and-bucket-name}

Local Eml 根据存储桶和区域拼出的地址不存在。请检查已保存连接中的区域：它必须是存储桶的 AWS 区域代码，例如 `ap-northeast-2`，而不是城市名称。然后检查存储桶名称是否有输入错误。对于兼容 S3 的服务，请改为检查端点 URL，并尝试开启**路径样式寻址**。参阅 [S3 存储桶](./import#s3-bucket)。

## 查找日志文件 {#finding-the-log-file}

在 Linux 和 macOS 上：

```bash
tail -F ~/.local-eml/logs/local-eml.log
```

`-F` 会在日志于午夜轮转之后继续跟踪。之前的日志在它旁边的 `local-eml-YYYY-MM-DD.log` 中，保留 30 天。在 Windows 上，文件是 `%USERPROFILE%\.local-eml\logs\local-eml.log`。如果需要更多细节，请在服务的环境中设置 `LOCAL_EML_LOG_LEVEL=debug`。日志中包含主题和邮箱地址，所以分享之前请删除所有隐私内容。

## 报告问题 {#reporting-a-bug}

请在 [github.com/hwhang0917/local-eml/issues](https://github.com/hwhang0917/local-eml/issues) 提交 issue。请附上你的版本（显示在**设置 → 关于**下）、操作系统、使用的是双击运行的版本还是后台服务，以及日志中的相关内容。
