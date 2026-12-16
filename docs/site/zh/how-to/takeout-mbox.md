# 如何查看 Google 导出（Takeout）的 .mbox 文件

Google 导出（Takeout）会把你的 Gmail 导出为一个或多个 `.mbox` 文件。大多数邮件应用无法直接打开它们。Local Eml 可以导入这些文件，并把每封邮件变成可搜索的 `.eml` 文件。

## 1. 从 Google 导出（Takeout）导出 {#_1-export-from-google-takeout}

1. 前往 [takeout.google.com](https://takeout.google.com)。
2. 点击**取消全选**，然后勾选**邮件**。如果只需要部分标签，点击**包含所有邮件数据**并选择它们。
3. 选择接收导出内容的方式和文件大小，然后点击**创建导出**。准备好后 Google 会给你发邮件。邮箱较大时，这可能需要几小时甚至几天。
4. 下载归档。其中 `Takeout` 文件夹下的 `Mail` 文件夹（名称随账号语言而定）中有一个或多个 `.mbox` 文件，通常以你的标签命名，例如 `All mail Including Spam and Trash.mbox`。

## 2. 导入 Local Eml {#_2-import-into-local-eml}

1. 打开 Local Eml，前往**导入**。
2. 直接把 Takeout 的 `.zip` 拖到页面上，或者解压后拖入 `.mbox` 文件。从 zip 导入时，每个 `.mbox` 会成为一个以标签命名的文件夹。如果 Takeout 把导出分成了多个 zip（`-001`、`-002`……），请逐个导入。
3. 等待导入完成。即使 Takeout 给你的文件有重叠，每封邮件也只会导入一次。你可以随时取消。

大型导出需要一段时间才能导入完，但完成之后，即使邮件超过 10 万封，浏览和搜索也很快。

## 3. 检查和搜索 {#_3-check-and-search}

打开**邮件库**。邮件保留了原始的日期、发件人和附件。用日期范围筛选来查找某个时期，或按发件人、主题、正文搜索。

## 同时收取新邮件 {#getting-new-mail-too}

Takeout 导出是一次性的副本。如果希望新的 Gmail 邮件持续到达，请同时通过 IMAP 连接 Gmail；[释放 Gmail 存储空间](./free-up-gmail)中有具体做法。两种方式可以并用。邮件库中已有的邮件会被跳过。
