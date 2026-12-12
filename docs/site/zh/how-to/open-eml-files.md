# 如何在 Windows 和 Mac 上打开 .eml 文件

`.eml` 文件是以文件形式保存的一封电子邮件，正文和附件都在里面。通常在以下情况下你会得到这种文件：从邮件应用中保存邮件、有人把邮件作为附件转发给你，或备份工具把邮箱逐封导出。

如果你配置了邮件应用，Windows 和 macOS 可以用它打开单个 `.eml` 文件。但如果是一整个文件夹的 `.eml`，或者你不想把它们加进邮件账号，用 Local Eml 这样的查看器会更方便。

## 用 Local Eml 打开 .eml 文件 {#open-eml-files-with-local-eml}

1. 从[最新版本](https://github.com/hwhang0917/local-eml/releases/latest)下载适合你系统的 Local Eml 并打开。如果第一次运行时 Windows 或 macOS 显示警告，[安装](../install)页面说明了该怎么做。
2. 会打开一个浏览器窗口，显示**导入**页面。把你的 `.eml` 文件或它们所在的文件夹拖到上面。包含 `.eml` 文件的 `.zip` 也可以。
3. 前往**邮件库**页面。每封邮件按日期列出，并显示发件人和主题。点击其中一封即可阅读。

附件列在邮件下方，图片、PDF、音频、视频、Hangul（HWP、HWPX）、Word（DOCX）、Excel（XLSX、XLS）、源代码和 Markdown 文件都可以预览。预览在应用内部绘制，文档绝不会离开你的电脑。托管在互联网上的图片只有在你点击加载后才会加载，因此发件人无法得知你打开了邮件。

## 搜索一个文件夹的 .eml 文件 {#search-a-folder-of-eml-files}

在搜索框中输入内容，即可查找所有已导入邮件的发件人、主题和正文。中文、日文和韩文也都能搜，还能按读音查找（`bj`、`tokyo`、`ㅎㄱ`）。参阅[搜索](../search)。

## 保留它们，或不留任何痕迹 {#keep-them-or-leave-nothing-behind}

导入会把邮件复制到 Local Eml 自己的文件夹中。你的原始文件不会被改动。如果只想看看而不保留任何内容，请先开启[临时会话](../privacy#temporary-sessions)。

## 其他格式 {#other-formats}

Local Eml 还能打开来自 [Google 导出](./takeout-mbox)、Thunderbird 和 Apple 邮件的 `.mbox` 文件，以及 Outlook 的 [`.pst` 文件](./pst-without-outlook)。
