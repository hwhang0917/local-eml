# 从设计上只读

Local Eml 是归档工具，不是邮件客户端。它从邮件当前所在的地方读取邮件，绝不改动来源：不会删除、移动、标为已读或改写任何邮件。本页列出每种导入做了什么，以及你可以如何自己验证这两项保证。

## 每种导入做了什么 {#what-each-import-does}

| 来源 | Local Eml 做什么 | 它绝不做什么 |
|---|---|---|
| IMAP 邮箱 | 用 `EXAMINE` 打开每个文件夹（这是 IMAP 中以只读方式打开文件夹的方法），并用 `BODY.PEEK[]` 下载每封邮件，这会让邮件保持未读。后台同步和实时推送（IDLE）以同样的方式打开 `INBOX`。 | 发送 `SELECT`、`STORE`（已读、星标等标志）、`EXPUNGE`、`MOVE`、`COPY`、`APPEND`，或创建、重命名、删除文件夹。 |
| `.eml` 文件和文件夹 | 浏览器把你拖入或选择的每个文件的副本交给 Local Eml。 | 移动、重命名或删除原始文件。Local Eml 甚至不知道它们在你磁盘上的什么位置。 |
| `.zip`、`.mbox`、`.pst` | 从头到尾读取上传的副本，然后删除这份临时副本。 | 写入归档文件。`.pst` 由 Local Eml 自己读取，所以 Outlook 也不会打开它。 |
| S3 存储桶 | 列出存储桶内容（`ListObjectsV2`）并下载每个 `.eml`（`GetObject`）。 | 上传、覆盖或删除它所导入的存储桶中的任何内容。 |

你在 Local Eml 中设置的星标、已读标记和分类保存在 Local Eml 自己的数据库中。它们绝不会回传到服务器，所以阅读归档会让你的邮箱保持原样。在 Local Eml 中删除邮件只会移除 Local Eml 的副本。

Local Eml 只会在自己的数据文件夹之外的两个地方写入，而且只在你要求时：[导出](./backup#exporting)（下载 `.zip`，或你指定的 S3 存储桶）和备份到你选择的文件夹的[自动备份](./backup#automatic-backup)。

## 为 IMAP 保证兜底的测试 {#the-test-that-backs-the-imap-guarantee}

写在文档里的保证可能会与代码脱节。这一项保证在每次变更时都由一项测试来检查，即 [`imap_readonly_test.go`](https://github.com/hwhang0917/local-eml/blob/main/internal/importer/imap_readonly_test.go)，它在 [CI](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml) 中作为独立的步骤 **Read-only guard (IMAP never writes)** 运行。

该测试通过 TLS 启动一个模拟 IMAP 服务器，并让 Local Eml 真正的 IMAP 代码对它运行：文件夹扫描、两个文件夹的完整导入、新邮件到达后的增量同步，以及实时推送监视器。它监视两个层面：

- **客户端发送的每一条命令。** 只允许读取命令（`LOGIN`、`LIST`、`EXAMINE`、`UID SEARCH`、`UID FETCH`、`IDLE`、`LOGOUT` 等少数几条）。其他任何命令都会让测试失败，会把邮件标为已读的 `FETCH` 也一样。
- **服务器的邮箱。** 会改动邮箱的方法会拒绝执行并记录一次违规。测试结束时，每封邮件都必须仍在服务器上并且仍是未读，邮件库中保存的每封邮件也必须恰好以服务器发来的字节的 SHA-256 命名。

第二项测试 `TestReadOnlyGuardCatchesWrites` 会连接一个确实进行写入的客户端（`SELECT`、`STORE \Seen`、`COPY`、`MOVE`、`EXPUNGE`、`APPEND`、不带 `PEEK` 的 `FETCH`），并检查守卫能否逐一捕获。所以第一项测试不可能仅仅因为守卫什么都没看见而通过。

要在你自己的机器上运行这两项测试：

```sh
go test ./internal/importer -run 'TestIMAPImportNeverWritesToTheMailbox|TestReadOnlyGuardCatchesWrites' -v
```

## 校验你的邮件库 {#verify-your-library}

每封邮件都保存为 `eml/<sha256>.eml`，以它到达时的字节的 SHA-256 命名。这个指纹在导入时取得，同时也是邮件在数据库中的键，所以只要有改动，文件和它的名称就会对不上。

**设置 → 维护 → 校验邮件库**会重新读取每一封邮件，并与它的指纹比对。结果类似这样：

> 10,412 封邮件中有 10,412 封未发生变化。

指纹一致即可证明文件自导入以来连一个字节都没有变过。校验只读取；除了自己的结果之外不写入任何内容。如果有不一致的地方，页面会列出这些邮件：

| 结果 | 含义 | 该怎么办 |
|---|---|---|
| 已更改 | `.eml` 文件在导入后被修改过，可能是其他程序所为，也可能是磁盘损坏。 | 从[备份](./backup#automatic-backup)中恢复，或从原始来源重新导入。 |
| 缺失 | 文件已被删除或移出 `eml/` 文件夹。 | 同上。在该邮件上点击**删除**可以移除空条目。 |
| 无法读取 | 文件存在但无法读取，通常是权限问题。 | 检查文件的权限，然后重新校验。 |

邮件客户端无法提供这一点，因为它一直在改动邮件。只读取的归档工具则可以。
