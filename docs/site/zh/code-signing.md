# 代码签名政策

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).
（免费代码签名由 [SignPath.io](https://about.signpath.io/) 提供，证书由 [SignPath Foundation](https://signpath.org/) 提供。）

Local Eml 已申请加入 SignPath Foundation 计划，为 Windows 程序 `local-eml-windows-amd64.exe` 和 `local-eml-windows-arm64.exe` 签名。v0.20.0 及更早的版本没有签名。

## 如何为版本签名

- 每当推送带签名的版本标签时，所有 Windows 程序都由 [GitHub Actions](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml) 在 GitHub 自己的机器上，从本仓库的源代码构建。
- 只为这样从 Local Eml 自身源代码构建的程序签名，在其他地方构建的程序一律不签名。
- 每一次签名请求都会在版本发布前人工批准。

## 团队角色

Local Eml 只有一位维护者，承担所有角色：

| 角色 | 成员 |
|---|---|
| 提交者和审阅者 | [hwhang0917](https://github.com/hwhang0917) |
| 批准者 | [hwhang0917](https://github.com/hwhang0917) |

外部贡献以拉取请求的形式提交，合并前会经过审阅。

## 隐私政策

除非用户或安装、运行本程序的人明确要求，本程序不会向其他联网系统传输任何信息。

Local Eml 只连接你自己设置或要求的地方（例如你的邮件服务器、存储桶和你选择加载的远程图片），以及用于检查更新的 GitHub，检查更新可以关闭。[网络连接](./network)列出了它可能建立的每一个连接，**离线模式**可以全部阻止。存储了什么、存在哪里，请参阅[隐私与数据](./privacy)。
