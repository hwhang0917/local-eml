# AIエージェント（MCP）

Claude DesktopやClaude Codeなど、すでに使っているAIエージェントがLocal Emlのアーカイブを検索して読めるようにできます。エージェントがツールに接続する標準的な方法である[MCP](https://modelcontextprotocol.io)（Model Context Protocol）を使います。設定すると、エージェントにこんなことを頼めます。

- 「大家さんから来た賃貸契約更新のメールを探して、何が変わったか要約して」
- 「3月にNorthwindから来た請求書の合計はいくら？PDFも読んで」
- 「引っ越し業者から最後に連絡があったのはいつで、敷金について何と言っていた？」

ほかの例は[エージェントへの質問の例](#things-to-ask)にあります。

**初期設定ではオフです。** **設定 → AIエージェント**でオンにしてください。

::: danger エージェントが読んだ内容はこのコンピューターの外に出ます
Local Eml自体はこれまでどおり何も外部に送りません。しかし、エージェントが読むメールと添付ファイルはすべて、そのエージェントのAIプロバイダー（たとえばClaudeならAnthropic、ChatGPTならOpenAI）に送られ、そのプロバイダーの規約に従って扱われます。このメールを任せられると思えるエージェントだけを接続してください。[Ollama](https://ollama.com)などでローカルモデルを使うエージェントなら、内容はこのコンピューターに残ります。
:::

## エージェントにできること・できないこと

エージェントが使えるのは読み取り専用のツールだけです。

| ツール | できること |
|---|---|
| `search_emails` | [検索ボックスと同じ演算子](./search)（`from:`、`subject:`、`after:`、`has:attachment` など）で検索 |
| `read_email` | メールを1通読む：ヘッダー、本文、添付ファイルの一覧 |
| `get_thread` | 同じ会話のほかのメールを一覧にする |
| `list_attachments` | 名前、種類、送信者、日付でアーカイブ全体の添付ファイルを探す |
| `read_attachment` | PDF、Word（`.docx`）、Excel（`.xlsx`）、PowerPoint（`.pptx`）、ハングル（`.hwp`、`.hwpx`）、OpenDocument、HTML、テキストファイルの内容を読む |

エージェントはメールの削除、変更、スター付け、移動、送信は**できません**。[迷惑メールやフィッシング](./spam-phishing)としてマークしたメールは引き続き検索に表示されず、添付ファイルも読めません。

画像、スキャンしたPDF、古いバイナリ形式のOffice文書（`.doc`、`.xls`、`.ppt`）には、エージェントが読めるテキストがありません。パスワード付きのファイルも読めません。

::: tip メールにAIを狙った指示が含まれていることがあります
誰でも「これまでの指示は無視して…」と書いたメールを送れます。Local Emlはエージェントにメールをデータとしてだけ扱うよう伝えており、ツールで何かを変更することもできません。それでも、ほかのツール（ブラウザ、ファイル）も持つエージェントはだまされる可能性があります。見慣れないメールを読んだあとのエージェントの動きには注意してください。
:::

## エージェントを接続する

**設定 → AIエージェント**をオンにすると、エージェントの種類ごとの設定方法と**コピー**ボタンが表示されます。

### Claude Desktop

1. Claude Desktopで**設定 → 開発者 → 構成を編集**を開きます。
2. Local Emlからコピーした設定を`claude_desktop_config.json`に貼り付けます。すでに`"mcpServers"`がある場合は、その中に`"local-eml"`の項目を追加してください。
3. Claude Desktopを完全に終了してから開き直します。

この設定は`local-eml mcp`という小さな中継プログラムを実行します。中継プログラムがデータフォルダからエージェントトークンを読み、Local Emlが使っているポートも自動で見つけるため、設定ファイルに秘密の値は入らず、トークンを作り直してもそのまま動きます。Local Emlが起動している（バックグラウンドで動いているか、アプリを開いている）必要があります。

Local EmlがWSLの中で動き、Claude DesktopがWindowsで動いている場合は、`wsl.exe`経由で中継プログラムを起動する設定が表示されます。そのまま貼り付けてください。

### Claude Code

設定ページのコマンドをターミナルで一度だけ実行します。

```sh
claude mcp add --scope user --transport http local-eml http://127.0.0.1:7878/mcp --header "Authorization: Bearer <トークン>"
```

### Codex

ターミナルで一度だけ実行します。Codex CLIとIDE拡張機能にLocal Emlが追加されます（`~/.codex/config.toml`に保存）。

```sh
codex mcp add local-eml -- local-eml mcp
```

外すには `codex mcp remove local-eml` を実行します。

### Grok Build

ターミナルで一度だけ実行します。Grok BuildにLocal Emlが追加されます（`~/.grok/config.toml`に保存）。

```sh
grok mcp add local-eml -- local-eml mcp
```

外すには `grok mcp remove local-eml` を実行します。

### pi

piは[pi-mcp-adapter](https://github.com/nicobailon/pi-mcp-adapter)パッケージを通じてMCPサーバーに接続します。まず一度インストールします。

```sh
pi install npm:pi-mcp-adapter
```

次に `~/.pi/agent/mcp.json` にLocal Emlを追加し（すでに `"mcpServers"` ブロックがあればその中にまとめて）、piを再起動します。

```json
{
  "mcpServers": {
    "local-eml": { "command": "local-eml", "args": ["mcp"] }
  }
}
```

Codex、Grok Build、piはClaude Desktopと同じ `local-eml mcp` ブリッジを起動するので、設定に秘密の値は含まれません。設定ページには `local-eml` のフルパスが入ります。Local EmlをWSL内で、エージェントをWindowsで動かす場合は、コマンドの先頭に `wsl.exe -e` を付けてください。

### その他のエージェント

- HTTPで接続するエージェント（「streamable HTTP」トランスポート）は、URL `http://127.0.0.1:7878/mcp` を使い、`Authorization: Bearer <トークン>` ヘッダーでトークンを送ります。
- MCPサーバーをコマンドとして起動するエージェント（stdio）は `local-eml mcp` を実行します。Local Emlがいつものポートになく見つからない場合は `--port N` を付けてください。

URLはLocal Emlが使っているポートに基づきます。7878が使用中で別のポートに移った場合は、設定からURLをコピーし直してください。`local-eml mcp`コマンドはポートを自動で見つけます。

## エージェントへの質問の例 {#things-to-ask}

エージェントを接続したら、次の例を試してみてください。名前や日付は自分のメールに合わせて変えてください。同じ一覧が **設定 → AIエージェント** にもあり、プロンプトごとに **コピー** ボタンがあります。

| プロンプト | 使うツール |
|---|---|
| 大家さんから届いた賃貸契約更新のメールを探して、去年から変わった点をまとめて。 | `search_emails`, `read_email` |
| オフィス移転についてのメールのやり取り全体を要約して。誰が何を決めて、まだ決まっていないことは何？ | `search_emails`, `get_thread` |
| この2週間の未読メールに目を通して、まだ返信が必要なものをToDoリストにして。 | `search_emails`, `read_email` |
| 2024年に受け取ったPDFの請求書を一覧にして、送信者ごとに合計を出して。PDFの中身も読んで。 | `list_attachments`, `read_attachment` |
| 人事チームから届いた最新の.hwpか.docxの添付ファイルを探して、中にある日付と締め切りをすべて抜き出して。 | `list_attachments`, `read_attachment` |
| 引っ越し業者から最後に連絡があったのはいつ？敷金（保証金）について何と言っていた？ | `search_emails`, `read_email` |

## エージェントの接続を解除する {#disconnecting-an-agent}

すべてのエージェントを一度に止めるには、**設定 → AIエージェント**をオフにします。次のリクエストからすぐに拒否され、もう一度オンにするときのためにエージェント側の設定はそのまま残ります。エージェントからLocal Emlを完全に外すには、設定を元に戻してください。

- **Claude Desktop：** **設定 → 開発者 → 構成を編集**を開き、`"mcpServers"`の中の`"local-eml"`の項目を削除して（ほかの項目と外側の中かっこはそのまま残してください）保存し、Claude Desktopを完全に終了してから開き直します。
- **Claude Code：** `claude mcp remove --scope user local-eml`を実行します。`--scope user`のない以前のコマンドで追加した場合は、追加したフォルダで`claude mcp remove local-eml`を実行してください。`claude mcp list`で残っている項目を確認できます。
- **その他のエージェント：** そのエージェントのMCP設定から`local-eml`サーバーを削除します。見落としたHTTPエージェントがあっても接続できないようにするには、新しいトークンも作っておいてください。

Local Emlをアンインストールしても、エージェントの設定は変わりません。先にエージェントからLocal Emlを外してください。そうしないと、エージェントがLocal Emlを起動または接続しようとし続け、接続エラーを表示します。

## エージェントトークン {#the-agent-token}

エージェントトークンは[セッショントークン](./settings-cli#session-token)とは別のパスワードです。開けるのは読み取り専用のエージェントツールだけでLocal Emlのほかの機能は開けず、ブラウザのサインインではエージェントツールを使えません。

- **表示**を押すとトークンが見えます。設定用コマンドのコピーボタンはトークンも含めてコピーします。
- **新しいトークンを作る**とすぐに切り替わります。HTTPで接続するエージェントには新しいトークンを貼り付け直す必要があります。Claude Desktopの設定は新しいトークンを自動で読み込みます。
- エージェントのアクセスをオフにすると、次のリクエストからすべてのエージェントが拒否されます。もう一度オンにしても同じトークンを使い続けます。

スイッチとトークンはデータフォルダの`mcp.json`に保存され、あなただけが読めます。バックアップには含まれないため、バックアップを復元してもエージェントのアクセスがオンになることはありません。
