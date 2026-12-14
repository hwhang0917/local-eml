# 命令行

日常使用不需要命令行。它是为后台服务和脚本准备的。应用中的各项开关请参阅[设置](./settings)。

```text
local-eml <command> [flags]

  app [--ephemeral] [--offline]
                           在自己的窗口中打开；窗口关闭时停止（默认）
  serve [--port 7878] [--ephemeral] [--offline]
                           运行本地 Web 服务器（仅限环回地址）
  install [-y|--yes] [--port 7878]
                           登录时在后台启动（systemd/launchd/Windows 启动项）
  uninstall [-y|--yes]     停止并注销后台服务
  token                    输出 API 和浏览器所需的会话令牌
  mcp [--port N]           通过 stdio 连接 AI 智能体（参阅 AI 智能体）
  version | -V | --version
```

不带任何命令运行程序等同于 `app`。双击它时就是这种情况。

如果你运行 `serve` 时没有加 `--port`，而另一个程序已经在使用 7878，它会换到下一个空闲端口，最多尝试到 7897，日志中会写明它选了哪一个。后台服务的行为相同，除非你安装时指定了其他端口。如果你传入了 `--port`，就会按原样使用该端口，如果它已被占用，服务器会报错并停止。参阅[端口 7878 已被占用](./troubleshooting#port-7878-is-already-in-use)。

`install` 和 `uninstall` 会先请你确认。在脚本中加上 `--yes` 可以跳过询问。 再次运行 `install` 会替换之前安装的服务，除非传入 `--port`，否则保留原来的端口。用包管理器更新后，或想换端口时，可以这样做。

## 会话令牌 {#session-token}

只有你自己的电脑可以连接到 Local Eml，但这包括电脑上的每一个程序和每一个用户账户。所以服务器还会要求提供令牌：一个随机密码，保存在数据文件夹中名为 `session-token` 的文件里，只有你可以读取。

- 双击启动会自动为你登录。程序交给浏览器的是用令牌生成的一次性登录链接，而不是令牌本身。自你上次使用起，浏览器会保持登录 30 天。
- 如果你自己在浏览器中打开该地址，第一次会看到登录页面。它会说明如何打开命令提示符或终端，并为 `local-eml token` 命令提供**复制**按钮。运行它，然后粘贴它输出的令牌。
- 脚本在请求头中发送它：`curl -H "Authorization: Bearer $(local-eml token)" http://127.0.0.1:7878/api/stats`。

[临时会话](./privacy#temporary-sessions)有自己的令牌，双击启动时同样会替你处理好。

## 环境变量 {#environment-variables}

| 变量 | 作用 |
|---|---|
| `LOCAL_EML_PORT` | 安装脚本设置的端口。默认 `7878`。 |
| `LOCAL_EML_SYNC_INTERVAL` | 后台同步检查新 IMAP 邮件的频率，例如 `5m`，或 `off`。在应用中设置的值优先。 |
| `LOCAL_EML_EPHEMERAL` | `1` 会启动[临时会话](./privacy#temporary-sessions)。后台服务会忽略它。 |
| `LOCAL_EML_OFFLINE` | `1` 会以[离线模式](./network#offline-mode)启动，与 `--offline` 相同：没有 IMAP、S3、检查更新或远程图片，并且无法用设置中的开关关闭。 |
| `LOCAL_EML_WINDOW` | `browser` 会在 Chrome 或 Edge 窗口中打开应用，而不是使用它自己的窗口。如果应用自己的窗口在你的桌面环境中表现异常，请使用它。 |
| `LOCAL_EML_KEYRING` | `off` 会把用于加密已保存 IMAP 密码的密钥存放在文件中，而不是系统的安全存储中；如果密钥原本在安全存储里，会把它移出来。参阅[你的密码会怎样](./sync#what-happens-to-your-password)。 |
| `LOCAL_EML_MMAP` | `off` 或 `on` 决定应用是否通过内存映射读取数据库，优先于**设置 > 维护**。映射更快，但如果磁盘在读取过程中停止响应，应用会直接退出而不是显示错误。如果数据文件夹在网络共享或可移动磁盘上，请关闭它。未设置时由设置中的开关决定（默认开启）。 |
| `LOCAL_EML_LOG_LEVEL` | `debug`、`info`、`warn` 或 `error`。默认 `info`。 |

对于后台服务，请在服务自身的配置中设置这些变量：Linux 上的 systemd 单元、macOS 上的 LaunchAgent plist，或 Windows 的服务设置。
