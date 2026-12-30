# 导入邮件

所有邮件都通过**导入**页面进来。Local Eml 能认出已有的邮件并跳过它们，所以同样的内容导入两次也没有坏处。已删除的邮件再次导入时会回来，除非你选择了[不再恢复](./library#keep-deleted-mail-out)。你可以随时取消导入。

邮件进来之后，如何保留第二份副本请参阅[导出与备份](./backup)。

每次导入都显示为一张卡片，带有进度和日志。如果出了问题，日志会显示完整的错误信息。点击已完成卡片上的 × 可以把它收起来，或点击**清除已完成的任务**把它们全部移除。这只是整理页面：邮件仍然保持已导入。

![导入页面](https://local-eml.runfridge.dev/img/zh-CN/import.webp)

## 文件和文件夹 {#files-and-folders}

把下列任意内容拖到页面上，或点击选择：

- `.eml` 文件，可以一次一个，也可以是整个文件夹
- 包含 `.eml` 或 `.mbox` 文件的 `.zip` 文件，例如 Google Takeout 导出
- `.mbox` 文件，例如 Google 导出（Takeout）、Thunderbird 和 Apple 邮件导出的那种
- Outlook `.pst` 文件

无论是哪种格式，每封邮件都会作为单独的 `.eml` 文件保存到你的邮件库中。

## 重复邮件 {#duplicates}

只有当文件完全相同时，Local Eml 才会跳过一封邮件。同一封邮件仍然可能通过两条不同的途径进来两次，因为每条途径保存它的方式略有不同。例如，Google 导出的 `.mbox` 会添加一个标签邮件头，而 IMAP 不会。

**设置 → 重复邮件**通过 Message-ID 和日期找出这些副本，显示多余副本占用了多少空间，并为每封邮件保留一份。你可以选择保留哪一份，也可以一次移除所有多余副本，这时会保留最早导入的那一份。你对任何一份副本所做的操作（星标、已读状态、分类）都会转移到保留的那一份上。

## IMAP 邮箱 {#imap-mailbox}

IMAP 是邮件应用读取服务器上邮箱的标准方式。请输入服务器地址（主机）、端口、用户名和密码。大多数服务商使用 993 端口，它是加密的（TLS）。143 端口也可以使用，并会通过 STARTTLS 切换到加密连接。

### Outlook.com、Hotmail 和 Microsoft 365 {#microsoft}

Microsoft 已不再接受邮件应用用密码登录，所以 Microsoft 邮箱要换一种方式登录。在导入页面打开 **Outlook** 标签页。服务器固定为 `outlook.office365.com`，所以没有服务器和密码输入框。点击**使用 Microsoft 登录**，在 Microsoft 的页面上选择账户，并允许 Local Eml 读取你的邮件。你的地址会自动填好。

这就像把代客泊车钥匙交给别人：Microsoft 给 Local Eml 一把只能通过 IMAP 读邮件的钥匙，你的密码从不交出。你可以随时在 [account.microsoft.com](https://account.microsoft.com/privacy/app-access) 的**隐私 → 应用和服务**中收回这把钥匙（工作或学校账户在 [myapps.microsoft.com](https://myapps.microsoft.com)）。

如果运行 Local Eml 的电脑上没有浏览器（例如服务器上的后台服务），请点击**使用验证码登录**。Local Eml 会显示一个短验证码，在手机或任意电脑上打开 `microsoft.com/devicelogin`，输入验证码并登录即可。

也可以在另一台电脑上用平常的浏览器登录：允许访问后，Microsoft 跳转到的页面指向运行 Local Eml 的电脑，因此打不开。复制该标签页的完整地址，在 Local Eml 中打开**页面打不开？粘贴它的地址**并粘贴进去。

工作或学校账户可能会显示“需要管理员批准”。这表示你的组织只允许 IT 部门批准过的应用读取邮件。请让 IT 部门批准 Local Eml，或者改为从 Outlook 导出 `.pst`。

**文件夹。** 不扫描时只导入 `INBOX`。要选择其他文件夹，请点击**扫描**：Local Eml 会向服务器询问它的文件夹，并以复选框的形式显示出来，顶部有**全选**。服务器标记为已删除、垃圾邮件或 Gmail“所有邮件”的文件夹带有标签，方便你把它们排除在外。在文件夹视图中，每个邮箱都会成为该账户下的一个文件夹。

已保存的账户会记住所选的文件夹。如果其中有文件夹已不在服务器上，导入会停止，并列出服务器上实际存在的文件夹。

Local Eml 只读取。它下载副本，绝不会移动、标记或删除服务器上的任何内容。

点击**保存账户**即可保存连接信息，这样就不必再次输入。已保存的账户以卡片形式显示在标签页顶部（IMAP 账户在 IMAP 标签页，Microsoft 账户在 Outlook 标签页），点击其中一张即可填好表单。密码不会保存，每次都需要输入。唯一的例外是你用卡片上的开关为该账户开启了后台同步。已保存的 Microsoft 账户不同：它会保持登录，只需登录一次，之后导入和同步都无需再次登录。删除已保存的账户也会移除登录信息。参阅[接收新邮件](./sync)。

## S3 存储桶 {#s3-bucket}

Local Eml 会导入存储桶中某个前缀下找到的每一个 `.eml` 文件。请输入存储桶、区域、可选的键前缀、Access Key ID 和 Secret Access Key。如果两个密钥都留空，它会使用你电脑上已经配置好的凭证，即 `~/.aws/credentials` 或 `AWS_*` 环境变量。Secret Access Key 和会话令牌从不保存，所以每次都需要输入。

区域必须是 AWS 区域名称，例如 `ap-northeast-2`。Local Eml 会在导入开始前发现常见的输入错误，例如 `ap-northeast-02` 或 `Seoul`，并让你一键改成正确的名称。格式正确但它还不认识的名称只会得到一个警告，所以 AWS 以后新开的区域仍然可用。使用兼容 S3 的服务时不做这项检查。

### MinIO、Cloudflare R2、Backblaze B2 等 {#minio-cloudflare-r2-backblaze-b2-and-others}

提供 S3 存储的不只有 Amazon。MinIO、Cloudflare R2、Backblaze B2、Wasabi 以及许多家用 NAS 都能理解同样的命令，所以 Local Eml 也能与它们配合使用。

在**兼容 S3 的服务**框中，把服务的地址填入**端点 URL**。例如，R2 的地址形如 `https://<account-id>.r2.cloudflarestorage.com`，家庭网络中的 MinIO 服务器可能是 `http://nas.local:9000`。使用 AWS 时留空。

对于 MinIO 和大多数自己搭建的服务器，还要开启**路径样式寻址**。它会改变存储桶名称在地址中的位置：`nas.local:9000/mail` 而不是 `mail.nas.local:9000`。如果自托管的服务器提示存储桶不存在或连接失败，通常打开这个开关就能解决。区域留空时使用 `us-east-1`，这正是这些服务大多期望的值。

### 已保存的连接 {#saved-profiles}

点击**保存连接**即可保存除 Secret Access Key 以外的所有内容。已保存的连接以卡片形式显示在表单上方，在**导入**和**导出**页面都有，所以一个连接两边通用。每张卡片显示存储桶、前缀、区域或端点，以及它使用的是已保存的 Access Key ID 还是你电脑自身的凭证。点击卡片填好表单，然后输入 Secret Access Key。

删除已保存的连接只会忘掉已保存的信息。存储桶中的内容不会受到任何影响。
