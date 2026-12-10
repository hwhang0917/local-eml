# インストール

Local Emlの実行方法は2つあります。

- **[ダウンロードしてダブルクリック](#download-and-double-click)。** インストールは不要で、ウィンドウを開いている間だけ動きます。WindowsとmacOSではいちばん簡単な方法です。
- **[バックグラウンドで実行](#background-service)。** コンピューターの起動と同時に立ち上がり、新着IMAPメールを受信し続け、いつでも<http://localhost:7878>で開けます。インストールスクリプトかパッケージマネージャーを使います。

迷ったら1つ目の方法から始めてください。あとで切り替えても、メールはそのまま残ります。

## ダウンロードしてダブルクリック {#download-and-double-click}

**Windows：** [`local-eml-windows-amd64.exe`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-amd64.exe)をダウンロードしてダブルクリックします（ARMのノートPCでは[`-arm64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-arm64.exe)）。初めて開くとき、「**Windows によって PC が保護されました**」と表示されることがあります。まだ利用者の少ない新しいプログラムすべてに表示されるものです。**詳細情報**をクリックし、**実行**をクリックしてください。

**macOS：** Appleシリコンでは[`local-eml-darwin-arm64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-arm64.app.zip)、Intelでは[`local-eml-darwin-amd64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-amd64.app.zip)をダウンロードします。展開して**Local Eml**をダブルクリックします。Appleの公証を受けていないため、開発元を確認できないというメッセージが表示されます。**システム設定 → プライバシーとセキュリティ**でLocal Emlについてのメッセージの**このまま開く**をクリックし、もう一度アプリを開いてください（macOS 14以前ではアプリを右クリックして**開く**）。

**Linux：** [`local-eml-linux-amd64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64)（または[`-arm64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-arm64)）をダウンロードし、`chmod +x`で実行権限を付けて実行します。

Local Emlが専用のウィンドウで開きます。ウィンドウを閉じるとプログラムも終了し、何も残りません。開いている間にもう一度ダブルクリックすると、2つ目は起動せず、そのウィンドウが前面に出ます。トレイアイコンには**Local Emlを開く**と**終了**があります。

このウィンドウはシステムのWebビューを使います。WindowsではWebView2ランタイム（Windows 11には標準で含まれ、Windows 10ではEdgeと一緒に入ります）、macOSでは追加で必要なものはなく、LinuxではGTK 4とWebKitGTK 6.0（Debian 12 / Ubuntu 24.04以降の`libgtk-4-1`と`libwebkitgtk-6.0-4`）が必要です。ない場合はChromeかEdgeのウィンドウで開き、閉じてから約15秒後に終了します。常にブラウザのウィンドウを使うには`LOCAL_EML_WINDOW=browser`を設定します。バックグラウンドサービスがすでに動いている場合は、2つ目は起動せずサービスの画面が開きます。毎回空の状態で始めて何も残さないようにしたい場合は、[一時セッション](./privacy#temporary-sessions)を参照してください。

## バックグラウンドで実行 {#background-service}

### インストールスクリプト（おすすめ） {#install-script}

1つのコマンドで最新リリースをダウンロードし、改ざんされていないことを確認して、コンピューターの起動時に自動で立ち上がるように設定します。

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

```powershell
# Windows（PowerShell）
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

完了したら<http://localhost:7878>を開きます。初回はセッショントークンの入力を求められ、トークンを表示するコマンドも示されます。そのコマンドをターミナル（またはコマンド プロンプト）で実行し、表示されたトークンを貼り付けてください。トークンが必要な理由は[セッショントークン](./settings-cli#session-token)で説明しています。

別のポートを使うには、先に`LOCAL_EML_PORT`を設定します。`LOCAL_EML_PORT=9000 curl … | sh`、PowerShellでは`$env:LOCAL_EML_PORT=9000`です。どのポートでも、接続できるのは自分のコンピューターだけです。

### パッケージマネージャー {#package-managers}

パッケージマネージャーでインストールすると、アップデートもパッケージマネージャーが行います。

| システム | コマンド |
|---|---|
| macOS、Linux（Homebrew） | `brew install hwhang0917/tap/local-eml` |
| Windows（Scoop） | `scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket`<br>`scoop install hwhang0917/local-eml` |
| Windows（winget）¹ | `winget install hwhang0917.LocalEml` |
| Arch Linux、Manjaro（AUR） | `yay -S local-eml-bin` |
| Debian、Ubuntu、Fedora² | .debまたは.rpmをダウンロード（下記参照） |

Debian、Ubuntu：

```bash
curl -fLO https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.deb
sudo apt install ./local-eml-linux-amd64.deb
```

Fedora、RHEL：

```bash
sudo dnf install https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.rpm
```

インストール後に次のコマンドを一度実行すると、コンピューターの起動時に立ち上がるようになります。

```bash
local-eml install
```

¹ wingetへの登録はまだMicrosoftの審査待ちです。それまではScoopかインストールスクリプトを使ってください。<br>
² ARMでは`amd64`を`arm64`に置き換えてください。openSUSEでは.rpmのリンクで`sudo zypper install`を実行します。

## インストールせずにブラウザで使う

ブラウザのタブの中で本物のアプリを動かすバージョンが2つあります。どちらもパソコンの最新のChromeかEdgeが必要で、約30MBをダウンロードし、何もアップロードしません。

| | [デモ](https://local-eml.runfridge.dev/demo/) | [Web版（ベータ）](https://local-eml.runfridge.dev/app/) |
|---|---|---|
| 始め方 | サンプルのメールボックス、または自分のファイル | 自分のファイル |
| タブを閉じると | すべて消えます | このパソコンのこのブラウザで次に開いたときもメールが残っています |
| 別のブラウザやパソコンでは | | 空の状態から始まります。同期はされません |
| IMAP、S3、バックアップ、アップデート、AIエージェント | 使えません | 使えません |

Web版は、メールを自分で管理するファイルではなく、ブラウザの保存領域に保存します。閲覧データの消去、プライベートウィンドウの使用、ディスク容量の不足、（Safariで）7日間ページを開かなかった場合などに、ブラウザが削除することがあります。ときどきコピーをエクスポートし、失いたくないメールにはダウンロード版のアプリを使ってください。Web版のライブラリをダウンロード版のアプリに移す方法は[よくある質問](/ja/faq#web-to-desktop)をご覧ください。

## アップデート

| インストール方法 | アップデート方法 |
|---|---|
| インストールスクリプト | **設定 → 情報 → アップデートを確認**。サービスは自動で再起動します。 |
| ダブルクリック | 新しいファイルをダウンロードし、古いファイルの代わりに使います。 |
| Homebrew | `brew upgrade local-eml` |
| Scoop | Local Emlを終了してから`scoop update local-eml` |
| winget | `winget upgrade hwhang0917.LocalEml` |
| AUR | AURヘルパーでアップデート（例：`yay -Syu`） |
| .deb / .rpm | インストールのコマンドをもう一度実行 |

パッケージマネージャーでインストールした場合、アプリ内のアップデート機能はオフになり、代わりに使うコマンドが表示されます。`local-eml install`も実行している場合は、アップデート後にもう一度実行して、サービスが新しいバージョンで動くようにしてください。

## ダウンロードしたファイルの確認

ダウンロードしたファイルが本当にこのプロジェクトのリリース工程で作られたものかどうかを確認できます。各リリースファイルには[ビルドの来歴証明（attestation）](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations)が付いており、GitHub CLIで検証できます。

```bash
gh attestation verify local-eml-linux-amd64 --repo hwhang0917/local-eml
```

各リリースにはすべてのファイルのチェックサムを記載した`SHA256SUMS`ファイルも含まれています。

Linux版とWindows版には、プログラムを`.zip`にまとめたファイル（例: `local-eml-windows-amd64.zip`）もあります。ライセンス（`LICENSE.txt`）、含まれるオープンソース部品のライセンス（`THIRD_PARTY_NOTICES.txt`）、そのバージョンのソースコードへのリンクを記した`README.txt`が一緒に入っています。Local Emlを他の人に渡すときはこちらを使ってください。macOSアプリは同じファイルを**Local Eml.app/Contents/Resources**に収めており、どのコピーでも`local-eml license`で表示できます。

## アンインストール

AIエージェントを接続している場合は、先に[エージェントからLocal Emlを外してください](./ai-agents#disconnecting-an-agent)。削除を指定しない限り、メールは残ります。

**インストールスクリプトでインストールした場合：**

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh
```

```powershell
# Windows
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1 | iex
```

メールと設定も削除するには`--purge`を付けます。LinuxとmacOSでは`… | sh -s -- --purge`、Windowsでは`& ([scriptblock]::Create((irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1))) -Purge`です。

**パッケージマネージャーでインストールした場合：** バックグラウンドサービスを設定していれば先に`local-eml uninstall`を実行し、パッケージを削除します。`brew uninstall local-eml`、`scoop uninstall local-eml`、`winget uninstall hwhang0917.LocalEml`、`sudo pacman -R local-eml-bin`、`sudo apt remove local-eml`、`sudo dnf remove local-eml`のうち該当するものを使ってください。
