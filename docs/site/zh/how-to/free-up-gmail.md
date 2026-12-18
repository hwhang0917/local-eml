# 如何在不丢失邮件的情况下释放 Gmail 存储空间

Gmail 与 Google 云端硬盘和 Google 相册共用存储空间，而旧邮件往往占了其中很大一部分。借助 Local Eml，你可以在自己的电脑上保留一份完整、可搜索的邮件副本，然后再从 Gmail 中删除它们。

Local Eml 绝不会从 Gmail 中删除任何内容。它只下载副本。确认副本完整之后，在 Gmail 中删除什么由你自己决定。

## 方案 A：通过 IMAP 连接 {#option-a-connect-over-imap}

这种方式直接从 Gmail 下载，之后还可以持续收取新邮件。

1. **创建应用专用密码。** Gmail 不接受其他应用使用你的常规密码登录。如果还没有开启，请先在 Google 账号中开启两步验证。然后前往 [myaccount.google.com/apppasswords](https://myaccount.google.com/apppasswords)，创建一个名为“Local Eml”的密码，并复制它显示的 16 个字符。
2. 在 Local Eml 中前往**导入**，选择 **IMAP**。
3. 服务器填 `imap.gmail.com`，端口填 `993`，用户名填你的 Gmail 地址，密码填应用专用密码。
4. 要获取全部邮件，请把文件夹设为 `[Gmail]/All Mail`。这个名称取决于你的 Gmail 语言；中文界面下是 `[Gmail]/所有邮件`。如果只要收件箱，保留 `INBOX` 即可。
5. 点击**保存账户**并开始导入。邮件多的账号需要一段时间。你可以中途停止、以后继续，不会重复下载任何内容。

如果希望新邮件持续进来，请为已保存的账户开启后台同步。参阅[接收新邮件](../sync)。

## 方案 B：Google 导出（Takeout） {#option-b-google-takeout}

如果你不想创建应用专用密码，可以用 Google 导出（Takeout）导出邮件，再导入 `.mbox` 文件。这是一次性的副本。参阅[查看 Google 导出的 .mbox](./takeout-mbox)。

## 检查副本，然后从 Gmail 中删除 {#check-the-copy-then-delete-from-gmail}

1. 在 Local Eml 中打开[**统计**](../stats)，查看你有多少封邮件，以及它们涵盖的日期范围。
2. 打开几封旧邮件，包括一些带附件的，确认它们显示正常。
3. 在 Gmail 中搜索你已经复制的邮件，例如用 `older_than:5y` 查找五年以前的邮件。全部选中并删除。然后清空“已删除邮件”，因为 Gmail 会把删除的邮件在那里保留 30 天，清空之前空间不会释放。

请像对待其他重要文件夹一样备份你的 Local Eml 邮件库。**导出**会把它保存为一个 `.zip`，可以存放在任何地方。
