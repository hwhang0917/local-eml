# コマンドライン

普段使うぶんには、コマンドラインは必要ありません。バックグラウンドサービスとスクリプトのために用意されています。アプリ内の設定は[設定](./settings)をご覧ください。

```text
local-eml <command> [flags]

  app [--ephemeral] [--offline]
                           open in its own window; stops when the window closes (default)
  serve [--port 7878] [--ephemeral] [--offline]
                           run the local web server (loopback only)
  install [-y|--yes] [--port 7878]
                           start in the background at sign-in (systemd/launchd/Windows startup)
  uninstall [-y|--yes]     stop and unregister the background service
  token                    print the session token the API and a browser need
  mcp [--port N]           stdioでAIエージェントを接続（AIエージェントを参照）
  version | -V | --version
```

コマンドを付けずにプログラムを実行すると、`app`と同じ動作になります。ダブルクリックしたときはこの動作になります。

`serve`を`--port`なしで実行したとき、ほかのプログラムがすでに7878を使っていると、次の空きポート（7897まで）に移り、どのポートを選んだかをログに記録します。別のポートを指定してインストールしていなければ、バックグラウンドサービスも同じ動作です。`--port`を指定した場合はそのポートだけを使い、使われていればエラーで停止します。[ポート7878がすでに使われている](./troubleshooting#port-7878)を参照してください。

`install`と`uninstall`は先に確認を求めます。スクリプトで確認を省くには`--yes`を付けます。 `install`をもう一度実行すると、前にインストールしたサービスを置き換えます。`--port`を指定しない限り、ポートはそのままです。パッケージマネージャーで更新した後や、ポートを変えるときに使います。

## セッショントークン {#session-token}

Local Emlに接続できるのは自分のコンピューターだけですが、そこにはコンピューター上のすべてのプログラムとすべてのユーザーアカウントが含まれます。そのため、サーバーはトークンも要求します。トークンはランダムなパスワードで、データフォルダの`session-token`というファイルに保存され、読めるのはあなただけです。

- ダブルクリックすると、自動的にサインインされます。プログラムがブラウザに渡すのは、トークンから作った1回限りのサインイン用リンクで、トークンそのものではありません。ブラウザは最後に使ってから30日間サインインしたままになります。
- 自分でブラウザにアドレスを入力して開いた場合は、初回にサインインページが表示されます。コマンド プロンプトまたはターミナルの開き方が示され、`local-eml token`コマンド用の**コピー**ボタンがあります。コマンドを実行し、表示されたトークンを貼り付けてください。
- スクリプトからはヘッダーで送ります：`curl -H "Authorization: Bearer $(local-eml token)" http://127.0.0.1:7878/api/stats`

[一時セッション](./privacy#temporary-sessions)には専用のトークンが発行され、ダブルクリックした場合は同じように自動で処理されます。

## 環境変数

| 変数 | 内容 |
|---|---|
| `LOCAL_EML_PORT` | インストールスクリプトが設定するポート。既定値は`7878`。 |
| `LOCAL_EML_SYNC_INTERVAL` | バックグラウンド同期が新着IMAPメールを確認する間隔。たとえば`5m`、または`off`。アプリ内で設定した値が優先されます。 |
| `LOCAL_EML_EPHEMERAL` | `1`にすると[一時セッション](./privacy#temporary-sessions)で起動します。バックグラウンドサービスでは無視されます。 |
| `LOCAL_EML_OFFLINE` | `1`にすると`--offline`と同じく[オフラインモード](./network#オフラインモード)で起動します。IMAP、S3、アップデートの確認、外部画像をすべて止め、設定からはオフにできません。 |
| `LOCAL_EML_WINDOW` | `browser`にすると、専用ウィンドウの代わりにChromeかEdgeのウィンドウで開きます。専用ウィンドウがうまく動かない環境で使います。 |
| `LOCAL_EML_KEYRING` | `off`にすると、IMAPパスワードの暗号鍵をシステムの安全な保管場所ではなくファイルに置きます。すでに保管場所にある場合はファイルに戻します。[パスワードの扱い](./sync#what-happens-to-your-password)を参照してください。 |
| `LOCAL_EML_MMAP` | `off`または`on`で、データベースをメモリマッピングで読み込むかどうかを決めます。**設定 > メンテナンス**より優先されます。マップしたほうが速いのですが、読み込み中にディスクが応答しなくなると、エラーを表示せずにアプリが終了します。データフォルダーがネットワーク共有やリムーバブルドライブにある場合はオフにしてください。未設定なら設定画面のスイッチに従います(既定値はオン)。 |
| `LOCAL_EML_LOG_LEVEL` | `debug`、`info`、`warn`、`error`のいずれか。既定値は`info`。 |

バックグラウンドサービスの場合は、サービス自体の設定に指定します。Linuxではsystemdのユニット、macOSではLaunchAgentのplist、Windowsではサービスの設定です。
