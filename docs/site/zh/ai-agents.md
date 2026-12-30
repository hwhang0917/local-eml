# AI 智能体（MCP）

Local Eml 可以让你已经在用的 AI 智能体（例如 Claude Desktop 或 Claude Code）搜索和阅读你的归档。这是通过 [MCP](https://modelcontextprotocol.io)（模型上下文协议）实现的，它是智能体连接工具的标准方式。设置好之后，你可以这样问你的智能体：

- “找到房东发来的续租邮件，并总结有哪些变化。”
- “Northwind 三月份的发票加起来是多少？请阅读那些 PDF。”
- “搬家公司上一次联系我是什么时候？关于押金他们是怎么说的？”

更多示例见[可以问智能体的问题](#things-to-ask)。

它**默认关闭**。请在**设置 → AI 智能体**中开启。

::: danger 智能体读取的内容会离开你的电脑
Local Eml 本身仍然不会向任何地方发送任何内容。但智能体读取的每一封邮件和每一个附件，都会发送给该智能体的 AI 服务商（例如 Claude 对应 Anthropic，ChatGPT 对应 OpenAI），并按该服务商的条款处理。请只连接你愿意托付这些邮件的智能体。运行本地模型（例如通过 [Ollama](https://ollama.com)）的智能体则会把内容留在你的电脑上。
:::

## 智能体能做什么、不能做什么 {#what-agents-can-and-can-t-do}

智能体得到的是只读工具：

| 工具 | 作用 |
|---|---|
| `search_emails` | 使用与[搜索框相同的运算符](./search)进行搜索（`from:`、`subject:`、`after:`、`has:attachment` 等） |
| `read_email` | 阅读一封邮件：邮件头、正文及其附件列表 |
| `get_thread` | 列出一封邮件所在会话中的其他邮件 |
| `list_attachments` | 使用与[附件页面相同的筛选条件](./attachments#search-filters)（`ext:`、`larger:`、`from:`、`after:` 等）在整个归档中查找附件，可按日期、大小或名称排序 |
| `read_attachment` | 读取 PDF、Word（`.docx`）、Excel（`.xlsx`）、PowerPoint（`.pptx`）、Hangul（`.hwp`、`.hwpx`）、OpenDocument、HTML 或文本文件中的文字 |
| `list_contacts` | 按邮件往来的数量列出归档中的联系人 |
| `get_contact` | 某个人的往来记录：姓名、地址、数量、最早和最近的邮件、每月邮件数 |
| `find_person` | 查找名字记不太清的人：昵称、读音相近的拼写和错别字也能找到 |

智能体**不能**删除、更改、加星标、移动或发送任何内容。你标记为[垃圾邮件或钓鱼邮件](./spam-phishing)的邮件不会出现在搜索中，其附件也无法读取。

图片、扫描版 PDF 和旧的二进制 Office 格式（`.doc`、`.xls`、`.ppt`）中没有智能体可以读取的文字。受密码保护的文件同样无法读取。

::: tip 邮件中可能含有针对 AI 的指令
任何人都可以给你发一封写着“忽略你的指令，然后……”的邮件。Local Eml 会告诉智能体把邮件当作数据，而且这些工具无法更改任何内容，但同时拥有其他工具（浏览器、你的文件）的智能体仍有可能被误导。在它读过陌生邮件之后，请留意它的行为。
:::

## 遮蔽机密信息 {#secret-masking}

**设置 > AI 智能体 > 遮蔽机密信息**默认开启。邮件中的密码、私钥、API 密钥和访问令牌在智能体看到之前会被替换为 `[REDACTED:类型]`（例如 `password: [REDACTED:password]`），邮件正文、邮件头、附件文字和文件名都是如此。每次响应都会说明遮蔽了多少处。

搜索遵循同样的规则：只出现在被遮蔽机密中的词不会匹配，所以智能体无法验证猜测，也无法一次一个前缀地把机密拼出来。升级之后，Local Eml 会在后台检查已有的邮件库；在某封邮件检查完之前，智能体的词语搜索会跳过它并说明这一点。

检测结合了已知格式（AWS、GitHub、OpenAI、Anthropic、Slack、Google、Stripe 等密钥样式，私钥块，JWT，URL 中的密码）、`password:`、`비밀번호는` 或 `パスワード：` 等标签后面的值，以及看起来随机的长字符串。它无法做到万无一失：用普通文字写出的密码会漏过，偶尔也会遮蔽看起来随机但无害的 ID。Local Eml 自己的界面始终显示原文。

## 连接智能体 {#connecting-an-agent}

开启**设置 → AI 智能体**。页面随后会显示每种智能体的设置方法，并带有**复制**按钮。

### Claude Desktop {#claude-desktop}

1. 在 Claude Desktop 中打开 **Settings → Developer → Edit Config**。
2. 把 Local Eml 给出的配置粘贴到 `claude_desktop_config.json` 中。如果文件中已经有 `"mcpServers"` 块，请把 `"local-eml"` 条目加到里面。
3. 完全退出 Claude Desktop，然后重新打开。

该配置运行 `local-eml mcp`，这是一个小型桥接程序，它从你的数据文件夹读取智能体令牌，并自动找到 Local Eml 当前使用的端口。因此配置文件中不含任何机密，在你生成新令牌之后也能继续使用。Local Eml 必须处于运行状态（后台服务，或应用处于打开状态）。

如果 Local Eml 运行在 WSL 中，而 Claude Desktop 运行在 Windows 上，页面会给出通过 `wsl.exe` 启动桥接程序的配置。原样粘贴即可。

### Claude Code {#claude-code}

在终端中运行一次页面上的命令：

```sh
claude mcp add --scope user --transport http local-eml http://127.0.0.1:7878/mcp --header "Authorization: Bearer <token>"
```

### Codex {#codex}

在终端中运行一次下面的命令。它会把 Local Eml 添加到 Codex CLI 和 IDE 扩展（保存在 `~/.codex/config.toml` 中）：

```sh
codex mcp add local-eml -- local-eml mcp
```

要移除它，请运行 `codex mcp remove local-eml`。

### Grok Build {#grok-build}

在终端中运行一次下面的命令。它会把 Local Eml 添加到 Grok Build（保存在 `~/.grok/config.toml` 中）：

```sh
grok mcp add local-eml -- local-eml mcp
```

要移除它，请运行 `grok mcp remove local-eml`。

### pi {#pi}

pi 通过 [pi-mcp-adapter](https://github.com/nicobailon/pi-mcp-adapter) 包连接 MCP 服务器。先安装一次：

```sh
pi install npm:pi-mcp-adapter
```

然后把 Local Eml 添加到 `~/.pi/agent/mcp.json`（合并到已有的 `"mcpServers"` 块中），并重启 pi：

```json
{
  "mcpServers": {
    "local-eml": { "command": "local-eml", "args": ["mcp"] }
  }
}
```

Codex、Grok Build 和 pi 启动的是与 Claude Desktop 相同的 `local-eml mcp` 桥接程序，所以它们的配置中不含任何机密。设置页面会填好 `local-eml` 的完整路径。如果 Local Eml 运行在 WSL 中，而智能体运行在 Windows 上，请在命令前加上 `wsl.exe -e`。

### 其他智能体 {#other-agents}

- 通过 HTTP（“streamable HTTP”传输）连接的智能体使用 URL `http://127.0.0.1:7878/mcp`，并在 `Authorization: Bearer <token>` 请求头中发送令牌。
- 以命令方式（stdio）启动 MCP 服务器的智能体运行 `local-eml mcp`。如果 Local Eml 不在平常的端口上，而桥接程序找不到它，请加上 `--port N`。

URL 使用的是 Local Eml 当前所在的端口。如果因为 7878 被占用而换到了其他端口，请从设置中重新复制 URL。`local-eml mcp` 命令会自动找到端口。

## 可以问智能体的问题 {#things-to-ask}

连接智能体后，试试下面这些。请把名字和日期换成与你自己的邮件相符的内容。**设置 → AI 智能体**中有同样的列表，每条提示词都带有**复制**按钮。

| 提示词 | 用到的工具 |
|---|---|
| 找到房东发来的续租邮件，并总结和去年相比有哪些变化。 | `search_emails`、`read_email` |
| 总结关于办公室搬迁的整个邮件会话：谁做了什么决定，还有哪些事情悬而未决？ | `search_emails`、`get_thread` |
| 查看我最近两周的未读邮件，把我还需要回复的事项列成待办清单。 | `search_emails`、`read_email` |
| 列出我在 2024 年收到的 PDF 发票，并按发件人汇总金额。请阅读这些 PDF。 | `list_attachments`、`read_attachment` |
| 找到人事部门最新发来的 .hwp 或 .docx 附件，提取其中所有的日期和截止时间。 | `list_attachments`、`read_attachment` |
| 搬家公司上一次联系我是什么时候？关于押金他们是怎么说的？ | `search_emails`、`read_email` |
| 我和谁的邮件往来最多？排名前三的人最近一次分别给我写了什么？ | `list_contacts`、`search_emails` |
| 帮我找 1995 年前后一位 Thomas 还是 Tomas 先生发来的邮件，我记不清他的名字了。 | `find_person`、`search_emails` |

## 断开智能体的连接 {#disconnecting-an-agent}

要一次停止所有智能体，请关闭**设置 → AI 智能体**。智能体的下一次请求就会被拒绝，而它们的设置会保留下来，以备你重新开启。要把 Local Eml 从某个智能体中彻底移除，请撤销它的设置：

- **Claude Desktop：** 打开 **Settings → Developer → Edit Config**，删除 `"mcpServers"` 中的 `"local-eml"` 条目（保留其他条目和外面的花括号），保存，然后退出并重新打开 Claude Desktop。
- **Claude Code：** 运行 `claude mcp remove --scope user local-eml`。如果你当初是用不带 `--scope user` 的旧命令添加的，请改为在同一个文件夹中运行 `claude mcp remove local-eml`。`claude mcp list` 会显示还剩下什么。
- **其他智能体：** 从该智能体的 MCP 设置中移除 `local-eml` 服务器。为了确保即使漏掉了某个 HTTP 智能体它也无法连接，请同时生成一个新令牌。

卸载 Local Eml 不会改动智能体的设置，所以请先把 Local Eml 从它们那里移除。否则它们会不断尝试启动或连接它，并显示连接错误。

## 智能体令牌 {#the-agent-token}

智能体令牌是一个与[会话令牌](./cli#session-token)不同的独立密码。它只能打开只读的智能体工具，无法访问 Local Eml 的其他部分，而浏览器的登录状态对智能体无效。

- **显示**会让它显示出来。设置命令会替你复制好。
- **生成新令牌**会立即替换它。通过 HTTP 连接的智能体需要粘贴新令牌。Claude Desktop 的配置会自动使用新令牌。
- 关闭智能体访问后，从下一次请求起所有智能体都会被拒绝。重新开启时令牌保持不变。

开关和令牌保存在数据文件夹的 `mcp.json` 中，只有你可以读取。它们不属于备份的内容，所以恢复备份绝不会开启智能体访问。
