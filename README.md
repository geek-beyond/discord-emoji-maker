# Discord Emoji Maker

Discordの`/emoji`からテキストを入力し、128×128の透過PNGを生成してサーバー絵文字に登録するBotです。文字色・縁色のパレット、HEX入力、手動改行、文字サイズの自動調整、本人だけに見えるプレビューに対応しています。

Cloudflare Workers上でGo WASMを実行します。[workers-go](https://github.com/syumai/workers-go)を使い、HTTP処理・署名検証・権限確認・画面構築・画像生成・D1保存・Discord REST呼び出しをGoで実装しています。Workers用のJavaScriptはビルド時に生成します。Wranglerもmiseで導入し、Node.jsはその実行に使います。画像アップロード、ステッカー、アニメーション、Activitiesは扱いません。

## セットアップ

[Discordアプリ作成・Cloudflareへの配置手順](docs/setup.md)を参照してください。認証情報は一時的な`.dev.vars`からWorkersのSecretsへ登録し、登録後にファイルを削除します。

```sh
mise trust
mise install
mise run init
mise run check:all
```

Git hooksの利用にはGit 2.54以上、Actionsのlockfile検証には`gh actions-lock`が必要です。GitHub CLIで認証し、拡張がなければ`gh extension install github/gh-actions-lock --pin v0.5.1`で導入します。

## 開発

`mise run dev`でGoをWASMへビルドし、ローカルのWorkersランタイムとD1で起動します。

```sh
cp .dev.vars.example .dev.vars
# .dev.varsにDiscordの設定を記入する。
mise exec -- wrangler d1 migrations apply DB --local
mise run dev
```

- テキストは改行を除いて30文字、最大3行です。空行やフォント未対応文字は受け付けません。
- 絵文字名は英数字・アンダースコアの2〜32文字です。
- プレビューの操作期限は30分です。操作した本人とサーバーを照合します。
- 登録には利用者とBotの絵文字作成権限が必要です。管理権限も利用者の権限確認に含めます。
- 登録結果が通信障害などで不明になった場合は自動再送しません。サーバーの絵文字一覧を確認してください。

D1には30分間の操作状態とプレビュー画像を保存します。revisionとstateを条件に更新し、別のWASMインスタンスから同時に操作されても二重登録を防ぎます。`migrations/0001_sessions.sql`はこのテーブルと期限のインデックスを作ります。

pre-commitは`mise run check`、pre-pushは`mise run check:all`を実行します。GitHub Actionsでも同じtasksを名前付きステップで実行します。`check:all`はGo・画像生成・Workerの結合確認、依存の脆弱性検査、Actionsの検査を含みます。結合テストもGoで記述し、Wrangler上のWASMとテスト専用のローカルD1を使います。Discord APIはGoのHTTPサーバーへ差し替えます。単独実行は`mise run build`の後に`mise run test:worker`です。Go単体テストは`mise run test:go`で実行します。ルートの`main.go`はWASM専用で、WASM向けのgo vet・ビルド・結合テストで検証します。

Go・Node.js・Wranglerは`mise.toml`で固定します。ツールの待機期間はmiseの`minimum_release_age = "7d"`、Wranglerのnpm依存は`npm_config_min_release_age = "7"`で指定します。Actionsはバージョンタグを使い、実行コミットを[actions.lock](.github/workflows/actions.lock)で固定します。更新時は`gh actions-lock`を実行して差分を確認してください。

[第三者ライセンス](THIRD_PARTY_NOTICES.md)も収録しています。

## 構成

Goはルートの単一モジュールで管理し、Workerの入口をルートの`main.go`、Botと描画処理を`internal/`に置きます。HTTP処理・D1・Discord APIは`internal/app/`、フォントと描画処理は`internal/renderer/`に置きます。実行コマンドとツールの導入は`mise.toml`で管理します。結合テストは`internal/app/worker_test.go`に置きます。
