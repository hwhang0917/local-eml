# コード署名ポリシー

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).
（無料のコード署名は[SignPath.io](https://about.signpath.io/)、証明書は[SignPath Foundation](https://signpath.org/)が提供しています。）

Local Eml は、Windows 向けプログラム `local-eml-windows-amd64.exe` と `local-eml-windows-arm64.exe` に署名するため、SignPath Foundation のプログラムに申請しています。v0.20.0 までのリリースには署名がありません。

## リリースへの署名の流れ

- Windows 向けプログラムはすべて、署名付きのバージョンタグが push されたときに、GitHub のマシン上で [GitHub Actions](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml) がこのリポジトリのソースからビルドします。
- 署名するのは、この方法で Local Eml 自身のソースからビルドしたプログラムだけです。ほかの場所でビルドしたものには署名しません。
- 署名のリクエストは、リリースを公開する前に一件ずつ手動で承認します。

## チームの役割

Local Eml のメンテナーは一人で、すべての役割を担っています。

| 役割 | 担当 |
|---|---|
| コミッター・レビュアー | [hwhang0917](https://github.com/hwhang0917) |
| 承認者 | [hwhang0917](https://github.com/hwhang0917) |

外部からの変更はプルリクエストで受け付け、マージする前にレビューします。

## プライバシーポリシー

このプログラムは、ユーザーまたはインストール・運用する人が明示的に求めない限り、ほかのネットワーク上のシステムに情報を送信しません。

Local Eml が接続するのは、メールサーバーやバケット、読み込むことにした外部画像など自分で設定・指示した接続先と、更新確認のための GitHub だけです。更新確認はオフにできます。接続先は[ネットワーク接続](./network)にすべて載っており、**オフラインモード**でまとめて止められます。何をどこに保存するかは[プライバシーとデータ](./privacy)をご覧ください。
