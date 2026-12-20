# Local Eml

[English](README.md) · [한국어](README_ko.md) · [日本語](README_ja.md) · [简体中文](README_zh.md) · **[ドキュメント](https://local-eml.runfridge.dev/docs/ja/)** · **[デモを試す](https://local-eml.runfridge.dev/demo/)** · **[Web版（ベータ）](https://local-eml.runfridge.dev/app/)**

[![CI](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml/badge.svg)](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fhwhang0917%2Flocal-eml%2Fbadges%2Fcoverage.json)](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml?query=branch%3Amain)
[![Release](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml/badge.svg)](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)
[![Downloads](https://img.shields.io/github/downloads/hwhang0917/local-eml/total)](https://github.com/hwhang0917/local-eml/releases)

**Outlookなしで、オフラインで。古いOutlookの`.pst`、Gmail、`.eml`のメールを開いて検索できます。**

Local Emlは、散らばった古いメールを自分のPCの一か所にまとめる無料のデスクトップアプリです。元のメールソフトがなくても、何年たっても探して読めます。

- **日本語は読みでも探せる。** `tokyo`で東京が見つかります。中国語はピンイン（`bj`で北京）、韓国語は初声（`ㅎㄱ`で한국）でも探せ、通常の全文検索ももちろん使えます。
- **読み取り専用の設計。** メールボックスは一切変更しません。IMAPで書き込みのコマンドを一つでも送ると、ビルドのたびに走るテストが失敗します（[確かめ方](https://local-eml.runfridge.dev/docs/ja/read-only)）。
- **無料・オープンソース。** GPL-3.0。アカウントも有料プランもテレメトリもありません。

![Local Emlのライブラリ画面](docs/intro/img/ja/library.webp)

メールクライアントではなく保管庫です。メールの作成、送信、返信はできません。メールボックスがいっぱいになったら、古いメールを取り出して通常の`.eml`ファイルとして保管しておけば、あとからいつでも探せます。デスクトップコンピューター専用で、接続できるのは自分のコンピューターだけです。

**インストールせずに試せます。** 次の2つは、どちらも本物のアプリをブラウザの中で動かします。最新のChromeかEdgeが必要で、ダウンロードは約30MB、何もアップロードされません。

- [ライブデモ](https://local-eml.runfridge.dev/demo/)は、サンプルのメールボックスで始めるか、自分のファイルを開けます。タブを閉じるとすべてリセットされます。
- [Web版（ベータ）](https://local-eml.runfridge.dev/app/)は、メールをそのパソコンのそのブラウザに保存し、次に開いたときも残っています（別のブラウザやパソコンでは空の状態から始まります）。ただし閲覧データの消去などでブラウザが削除することがあるため、コピーを保管し、失いたくないメールにはダウンロード版のアプリを使ってください。

## できること

- **どこからでもメールを取り込む。** `.eml`ファイル、フォルダ、`.zip`、`.mbox`（Google Takeout、Thunderbird）、Outlookの`.pst`を取り込めるほか、IMAPアカウント（Outlook.comとMicrosoft 365はMicrosoftでサインインするだけ）やS3バケット（AWS、またはMinIO、Cloudflare R2、Backblaze B2などのS3互換サービス）からメールを取得することもできます。メールがコンピューターの外に出ることはありません。AIエージェントに読ませることを自分で許可した場合だけは例外です。
- **すべてのメールをまとめて検索。** 差出人、宛先、件名、本文、添付ファイル名を検索でき、`from:alice`、`has:attachment`、`after:2019`などのフィルターも使えます。日本語・韓国語・中国語は設定なしで検索でき、発音でも探せます。日本語は読み（`tokyo`で東京、辞書を追加ダウンロードした場合）、中国語はピンイン（`bj`で北京）、韓国語は初声（`ㅎㄱ`で한국）で見つかります。よく使う検索は保存しておけます。
- **好みでフォルダーごとに見る。** フォルダー表示では、デスクトップのメールアプリのように、左にアカウントとフォルダー、中央にフォルダーのメール、右に開いたメールが並びます。フォルダーはメールの取り込み元をそのまま反映します。インポートで選んだIMAPフォルダー、または`.pst`、`.mbox`、`.zip`の中のフォルダーです。
- **昔のメールも誰にも知られずに読む。** 多くのメールには、開いたことを差出人に知らせる見えない画像が仕込まれていて、何年たっても動き続けます。Local Emlは外部画像を最初からブロックし、外部のスタイル、フォント、スクリプトも読み込まないので、何年も前のメールのトラッカーも反応しません。メールに埋め込まれた画像はそのまま表示され、それ以外も必要なときに読み込めます。
- **安全に読む。** HTMLメールは制限をかけたフレームの中に表示されます。リンクは実際の行き先を先に表示し、フィッシングらしいメールには警告が出ます。ハングル（HWP、HWPX）、Word、Excel、PowerPointの添付ファイルもアプリ内で開け、ソースコードやMarkdownは整形して表示し、ZIPは展開しなくても中のファイルを確認できます。どのメールも元の`.eml`ファイルとしてダウンロードできます。
- **添付ファイルを探す。** 添付ファイルページにはすべてのメールのファイルがまとまっているので、どのメールに付いていたか覚えていなくても、名前、種類、差出人、日付でPDFを見つけられます。ファイル名の検索はZIP添付ファイルの中も対象です。
- **人ごとに見る。** 連絡先ページには、アーカイブにいるすべての人がやり取りの多い順に並びます。人ごとのページで会話、送られてきたファイル、連絡を取っていた時期がわかり、検索では`with:`、`from:me`、`to:me`で同じメールを探せます。
- **新着メールを受け取る。** 保存したIMAPアカウントやOutlookアカウントでバックグラウンド同期をオンにすると、IMAP IDLEに対応したサーバーでは新着メールが数秒で届き、デスクトップ通知も受け取れます。パスワードやMicrosoftのサインイン情報は暗号化して保存され、その鍵はシステムのキーチェーン（資格情報マネージャー、キーチェーン、LinuxのSecret Service）に、それがない環境では自分だけが読めるファイルに置かれます。
- **整理する。** 自分で作ったものも含め、色分けカテゴリでメールを分けられます。複数のメールを選んで（Shiftを押しながらクリックすると間のメールをまとめて選択できます）まとめて分類したり、既読・未読にしたり、削除したりでき、読んでいるメールをその場で削除することもできます。メール全体を印刷したり、PDFとして保存したりできます。**設定 → 重複メール**では、2回取り込まれたメールを見つけて1つだけ残せます。
- **全体を把握する。** 統計ページでは、メール数の推移、メールが届く時間帯、多く送ってくる差出人、何が容量を使っているかがわかります。
- **持ち出す。** ライブラリ全体を1つの`.zip`としてエクスポートしたり、AWS S3やS3互換サービスにアップロードしたりできます。一部だけを渡したいときは、検索結果や選択したメールを`.eml`ファイル、1つの`.mbox`、PDFとしてエクスポートできます。
- **AIエージェントに聞く。** 希望すれば、ClaudeなどMCPに対応したエージェントがアーカイブを検索して読めるようにできます。読み取り専用で、自分でオンにするまではオフです。メール内のパスワードやキーは、エージェントに渡す前に伏せられます。
- **バックアップする。** 自動バックアップが、毎日または毎週、新しいメールを外付けドライブ、NAS、クラウドで同期しているフォルダにコピーします。パスフレーズで暗号化することもでき、オープンな形式の[age](https://age-encryption.org)なのでLocal Emlがなくても開けます。
- **オフラインで使う。** アカウント、利用状況の収集、テレメトリーはありません。アプリがインターネットに接続するのは、IMAP、S3、アップデートの確認、読み込むことにした外部画像だけで、[すべての接続の一覧](https://local-eml.runfridge.dev/docs/ja/network)をドキュメントで公開しています。オフラインモードをオンにするか`--offline`で起動すると、これらをすべて止めます。

ライトとダークのテーマを選べます（パソコンの設定に合わせることもできます）。色覚モードをオンにすると色で区別している箇所に文字や模様が加わり、文字サイズ、読みやすいフォント（Atkinson Hyperlegible、OpenDyslexic）、広めの間隔も選べます。詳しくは[`ACCESSIBILITY.md`](ACCESSIBILITY.md)を参照してください。アプリとドキュメントは日本語、英語、韓国語、中国語（簡体字）で利用できます。

## パフォーマンス

一般的な4コアのクラウドVMで、英語・韓国語・中国語・日本語で生成したメールと実際の添付ファイルを使って測定しました。

| | 1万通 | 10万通 |
|---|---|---|
| 閲覧 / ページの切り替え | 約1 ms | 約1 ms |
| 語句の検索 | 約5–30 ms | 約50–290 ms |
| 中国語・日本語の語句 | 約7–20 ms | 約55–140 ms |
| 初声、ピンイン、日本語の読み | 約15–25 ms | 約160–270 ms |
| 添付ファイル画面 | 約5–30 ms | 約50–230 ms |
| 取り込み中のメモリ | 約225 MB | 約280 MB |

検索に戻ったり次のページへ進んだりするのは、大きさにかかわらず約1 msです。実際のサイズの添付ファイルつきメール1万通（3.5 GB）は1分ほどで取り込め、ライブラリの容量はメールの容量に小さなインデックスを足した程度です。すべての測定値は[パフォーマンス](https://local-eml.runfridge.dev/docs/ja/performance)のページにあり、`make bench`（Docker）で自分でも測れます。

## インストール

**ダウンロードしてダブルクリック。** お使いのシステム用のファイルを入手して開きます。Local Emlは専用のウィンドウで開き、ウィンドウを閉じると終了します。インストーラーもアカウントも不要です。

- Windows：[`local-eml-windows-amd64.exe`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-amd64.exe)
- macOS：[`local-eml-darwin-arm64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-arm64.app.zip)（Appleシリコン）または[`-amd64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-amd64.app.zip)（Intel）
- Linuxなどほかのビルド：[最新リリース](https://github.com/hwhang0917/local-eml/releases/latest)

WindowsとmacOSでは初めて開くときに警告が表示されます。対処方法は[インストールガイド](https://local-eml.runfridge.dev/docs/ja/install#download-and-double-click)にあります。

**バックグラウンドで実行。** 1つのコマンドで、コンピューターの起動と同時に立ち上がり、新着IMAPメールを受信し続けるサービスとしてインストールできます。

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

```powershell
# Windows（PowerShell）
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

完了したら<http://localhost:7878>を開きます。初回はセッショントークンの入力を求められ、トークンを表示するコマンドも示されます。

**パッケージマネージャーでインストール。** インストール後に`local-eml install`を実行すると、バックグラウンドで動きます。

| システム | コマンド |
|---|---|
| macOS、Linux | `brew install hwhang0917/tap/local-eml` |
| Windows（Scoop） | `scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket`<br>`scoop install hwhang0917/local-eml` |
| Windows（winget） | `winget install hwhang0917.LocalEml` |
| Arch Linux | `yay -S local-eml-bin` |
| Debian、Ubuntu、Fedora | [リリースページ](https://github.com/hwhang0917/local-eml/releases/latest)の`.deb`、`.rpm` |

**AIエージェントに任せることもできます。** Claude CodeやCodexなど、コマンドを実行できるAIエージェントに次の文を貼り付けてください。何かを変更する前に、どの方法（ダブルクリック、バックグラウンドサービス、パッケージマネージャー）でインストールするかを先に尋ねます。

```text
https://local-eml.runfridge.dev/SKILL.md を読んで、このコンピューターにLocal Emlをインストールして。
```

ポートの変更、アップデート、ファイルの確認、アンインストールは[インストールガイド](https://local-eml.runfridge.dev/docs/ja/install)にあります。

## ドキュメント

手順ガイドは次のとおりです。

- [.emlファイルを開く](https://local-eml.runfridge.dev/docs/ja/how-to/open-eml-files)
- [Google データエクスポートの.mboxを見る](https://local-eml.runfridge.dev/docs/ja/how-to/takeout-mbox)
- [Outlookなしで.pstを開く](https://local-eml.runfridge.dev/docs/ja/how-to/pst-without-outlook)
- [Gmailの容量を空ける](https://local-eml.runfridge.dev/docs/ja/how-to/free-up-gmail)

[ドキュメント全体](https://local-eml.runfridge.dev/docs/ja/)では、[インポート](https://local-eml.runfridge.dev/docs/ja/import)、[エクスポートとバックアップ](https://local-eml.runfridge.dev/docs/ja/backup)、[検索](https://local-eml.runfridge.dev/docs/ja/search)（ハングルの初声検索を含む）、[添付ファイルの探し方](https://local-eml.runfridge.dev/docs/ja/attachments)、[連絡先](https://local-eml.runfridge.dev/docs/ja/contacts)、[ライブラリの統計](https://local-eml.runfridge.dev/docs/ja/stats)、[新着メールの受信](https://local-eml.runfridge.dev/docs/ja/sync)、[迷惑メールとフィッシングの警告](https://local-eml.runfridge.dev/docs/ja/spam-phishing)、[MCPでAIエージェントを接続する](https://local-eml.runfridge.dev/docs/ja/ai-agents)、[データの保存場所](https://local-eml.runfridge.dev/docs/ja/privacy)、[設定](https://local-eml.runfridge.dev/docs/ja/settings)、[コマンドライン](https://local-eml.runfridge.dev/docs/ja/cli)、[トラブルシューティング](https://local-eml.runfridge.dev/docs/ja/troubleshooting)についても説明しています。

## コントリビュート

ソースからビルドして実行する方法は[`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md)（英語）にあります。issueやプルリクエストを作成する前に[`CONTRIBUTING.md`](CONTRIBUTING.md)（英語）をお読みください。アクセシビリティの目標、既知の制限、問題の報告方法は[`ACCESSIBILITY.md`](ACCESSIBILITY.md)（英語）にあります。Local Emlが利用しているライブラリのライセンスは、アプリの**設定 → このアプリについて**で確認できます。

## ライセンス

[GNU General Public License v3.0](LICENSE)
