# インストール

Local Emlは1つの実行ファイルだけでできています。実行する方法は3つあります。

| | ダブルクリック | バックグラウンドサービス | パッケージマネージャー |
|---|---|---|---|
| ターミナルの使用 | 不要 | インストール時に1回 | インストール時に1回 |
| コンピューターの起動時に自動実行 | いいえ | はい | `local-eml install`を実行すれば、はい |
| 新着IMAPメールの受信 | ウィンドウを開いている間 | 常時 | `local-eml install`のあとは常時 |

迷ったら、最初の方法を使ってください。

## ダウンロードしてダブルクリック

[最新リリース](https://github.com/hwhang0917/local-eml/releases/latest)からお使いのシステム用のファイルをダウンロードして開きます。Local Emlが専用のブラウザウィンドウで開きます。ウィンドウを閉じると数分後にプログラムも終了し、裏で動き続けるものは何も残りません。

**Windows：** `local-eml-windows-amd64.exe`をダウンロードします（ARMのノートPCでは`-arm64`）。初めて開くとき、「**Windows によって PC が保護されました**」と表示されることがあります。これはまだ利用者の少ない新しいプログラムすべてに表示されるものです。**詳細情報**をクリックし、**実行**をクリックしてください。

**macOS：** Appleシリコン搭載Macでは`local-eml-darwin-arm64.app.zip`、Intel搭載Macでは`local-eml-darwin-amd64.app.zip`をダウンロードします。展開して**Local Eml**をダブルクリックします。App Storeから入手したアプリではなく、Appleの公証も受けていないため、開発元を確認できないというメッセージが表示されます。**システム設定 → プライバシーとセキュリティ**を開き、下にスクロールしてLocal Emlについてのメッセージを探し、**このまま開く**をクリックしてから、もう一度アプリを開いてください。macOS 14以前では代わりにアプリを右クリックして**開く**を選びます。

**Linux：** `local-eml-linux-amd64`または`-arm64`をダウンロードし、`chmod +x`で実行権限を付けて実行します。既定のブラウザで開きます。

この方法で実行した場合、新着メールが取得されるのはウィンドウを開いている間だけです。バックグラウンドサービスがすでに動いている場合、ダブルクリックしても2つ目のプログラムは起動せず、サービスの画面を表示するウィンドウが開きます。

ダブルクリックするたびに空の状態で始め、何も残さないようにしたい場合は、[一時セッション](./privacy#temporary-sessions)を参照してください。

## バックグラウンドサービス（Linux、macOS、Windows） {#background-service}

**Linux / macOS**

```bash
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

**Windows（PowerShell）**

```powershell
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

スクリプトは最新リリースをダウンロードし、ファイルが破損や改ざんを受けていないことを確認したうえで、Local Emlが自動的に起動するように設定します。完了したら<http://localhost:7878>を開いてください。初回はセッショントークンの入力を求められます。取得の手順は画面に表示されます。コマンド プロンプト（Windows）またはターミナル（macOS）を開き、**コピー**ボタンでコピーしたコマンドを貼り付けてEnterキーを押し、表示されたトークンを画面に貼り付けます。実行ファイルをダブルクリックして開くこともでき、その場合は自動的にサインインされます。トークンが必要な理由は[セッショントークン](./settings-cli#session-token)で説明しています。

7878以外のポートを使うには、スクリプトを実行する前に`LOCAL_EML_PORT`を設定します。たとえば`LOCAL_EML_PORT=9000 curl … | sh`、PowerShellでは`$env:LOCAL_EML_PORT=9000`です。どのポートを選んでも、接続できるのは自分のコンピューターだけです。

## パッケージマネージャー {#package-managers}

どの方法でも、プログラムがインストールされ、`local-eml`コマンドが使えるようになります。アップデートはパッケージマネージャーが行うため、この方法でインストールした場合、アプリ内のアップデート機能はオフになります。コンピューターの起動と同時に立ち上げてIMAPメールを受信し続けたい場合は、インストール後に`local-eml install`を一度実行してください。

**macOS・Linux：Homebrew**

```bash
brew install hwhang0917/tap/local-eml
```

**Windows：Scoop**

```powershell
scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket
scoop install hwhang0917/local-eml
```

ScoopはスタートメニューにもLocal Emlを追加します。Windowsは実行中のプログラムを置き換えられないため、`scoop update`の前にLocal Emlを終了してください。

**Windows：winget**

```powershell
winget install hwhang0917.LocalEml
```

::: info
wingetへの登録はまだ審査待ちです。承認されるまではScoopか上のいずれかの方法を使ってください。
:::

**Arch Linux・Manjaro：AUR**

```bash
yay -S local-eml-bin
```

ほかのAURヘルパーを使っても、`https://aur.archlinux.org/local-eml-bin.git`をクローンして`makepkg -si`を実行してもかまいません。

**Debian・Ubuntu・Linux Mint：.deb**

```bash
curl -fLO https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.deb
sudo apt install ./local-eml-linux-amd64.deb
```

**Fedora・RHEL：.rpm**

```bash
sudo dnf install https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.rpm
```

openSUSEでは同じリンクで`sudo zypper install`を実行します。ARMのコンピューターでは`amd64`を`arm64`に置き換えてください。.debと.rpmはパッケージリポジトリではなくリリースページから入手するため、`apt upgrade`や`dnf upgrade`では新しいバージョンが見つかりません。アップデートするには同じコマンドをもう一度実行してください。どちらもアプリケーションメニューにLocal Emlを追加します。

::: info
.debと.rpmはバージョン0.19.0から提供されます。
:::

## インストールせずにブラウザで使う

ブラウザのタブの中で本物のアプリを動かすバージョンが2つあります。どちらもパソコンの最新のChromeかEdgeが必要で、約30MBをダウンロードし、何もアップロードしません。

| | [デモ](https://hwhang0917.github.io/local-eml/demo/) | [Web版（ベータ）](https://hwhang0917.github.io/local-eml/app/) |
|---|---|---|
| 始め方 | サンプルのメールボックス、または自分のファイル | 自分のファイル |
| タブを閉じると | すべて消えます | このパソコンのこのブラウザで次に開いたときもメールが残っています |
| 別のブラウザやパソコンでは | | 空の状態から始まります。同期はされません |
| IMAP、S3、バックアップ、アップデート、AIエージェント | 使えません | 使えません |

Web版は、メールを自分で管理するファイルではなく、ブラウザの保存領域に保存します。閲覧データの消去、プライベートウィンドウの使用、ディスク容量の不足、（Safariで）7日間ページを開かなかった場合などに、ブラウザが削除することがあります。ときどきコピーをエクスポートし、失いたくないメールにはダウンロード版のアプリを使ってください。Web版のライブラリをダウンロード版のアプリに移す方法は[よくある質問](/ja/faq#web-to-desktop)をご覧ください。

## アップデート

- バックグラウンドサービス：**設定 → このアプリについて**でアップデートを確認し、インストールします。サービスは自動的に再起動します。
- ダブルクリック：リリースページから新しいファイルをダウンロードし、古いファイルの代わりに使います。
- Homebrew：`brew upgrade local-eml`
- Scoop：`scoop update local-eml`
- winget：`winget upgrade hwhang0917.LocalEml`
- AUR：AURヘルパーでアップデートします（例：`yay -Syu`）。
- .deb・.rpm：インストールのコマンドをもう一度実行します。

`local-eml install`も実行している場合は、パッケージマネージャーでアップデートしたあとに`local-eml install`をもう一度実行し、サービスが新しいバージョンで動くようにしてください。

## ダウンロードしたファイルの確認

ダウンロードしたファイルが本当にこのプロジェクトのリリース工程で作られたものかどうかを確認できます。各リリースファイルには[ビルドの来歴証明（attestation）](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations)が付いており、GitHub CLIで検証できます。

```bash
gh attestation verify local-eml-linux-amd64 --repo hwhang0917/local-eml
```

各リリースにはすべてのファイルのチェックサムを記載した`SHA256SUMS`ファイルも含まれています。

## アンインストール

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh

# Windows
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1 | iex
```

AIエージェントを接続している場合は、先に[エージェントからLocal Emlを外してください](./ai-agents#disconnecting-an-agent)。

パッケージマネージャーでインストールした場合は、バックグラウンドサービスを設定していれば`local-eml uninstall`で先に外し、インストールしたときと同じ方法でプログラムを削除します。`brew uninstall local-eml`、`scoop uninstall local-eml`、`winget uninstall hwhang0917.LocalEml`、`sudo pacman -R local-eml-bin`、`sudo apt remove local-eml`、`sudo dnf remove local-eml`のうち該当するものを使ってください。メールはそのまま残ります。それ以外の場合は上のスクリプトを使ってください。

プログラムとサービスを削除しますが、メールは残ります。メールと設定も一緒に削除するには、代わりに次のコマンドを使います。

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh -s -- --purge
```

```powershell
# Windows
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1))) -Purge
```
