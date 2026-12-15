# 如何在没有 Outlook 的情况下打开 .pst 文件

`.pst` 文件是以文件形式保存的 Outlook 邮箱。通常需要安装 Outlook 才能打开。Local Eml 可以自己读取 `.pst` 文件，所以你可以在任何电脑上翻看旧归档，包括 Mac 和 Linux。

## .pst 文件从哪里来 {#where-pst-files-come-from}

- 从 Outlook 导出：**文件 → 打开和导出 → 导入/导出 → 导出到文件 → Outlook 数据文件(.pst)**。
- Outlook 的自动存档功能，通常把文件保存在 `文档\Outlook 文件` 中。
- IT 部门或前雇主给你的一份邮箱副本。

## 在 Local Eml 中打开 {#open-it-in-local-eml}

1. 打开 Local Eml，前往**导入**。
2. 把 `.pst` 文件拖到页面上，或点击选择文件。
3. 等待导入完成。每封邮件及其附件都会以 `.eml` 文件的形式保存到你的邮件库中。

`.pst` 内部的文件夹不会保留。所有邮件显示在一个列表中，你可以通过搜索、日期或发件人来查找。也可以自己用分类来整理。

## 哪些情况不支持 {#what-doesn-t-work}

- **`.ost` 文件。** 这是 Outlook 对在线邮箱的临时副本，不是归档，Local Eml 无法读取。请改为从 Outlook 导出 `.pst`。
- **Outlook.com 账号。** 这种情况不需要 `.pst`：IMAP 导入可以[使用 Microsoft 账户登录](../import#microsoft)，直接下载邮箱。

如果某个 `.pst` 无法导入，请附上导入时的错误信息[提交 issue](https://github.com/hwhang0917/local-eml/issues)。不要附上文件本身，因为里面有你的邮件。
