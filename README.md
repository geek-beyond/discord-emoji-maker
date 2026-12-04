# Discord Emoji Maker

Discordの`/emoji`からテキストを入力し、128×128の透過PNGを生成してサーバー絵文字に登録するBotです。文字色・縁色のパレット、HEX入力、手動改行、文字サイズの自動調整、本人だけに見えるプレビューに対応しています。

Cloudflare Workers上で[workers-go](https://github.com/syumai/workers-go)を使い、HTTP処理・署名検証・権限確認・画面構築・画像生成・D1保存・Discord REST呼び出しをGoで実装しています。Workers用JavaScriptはビルド時に生成します。画像アップロード、ステッカー、アニメーション、Activitiesは扱いません。

## セットアップと開発

[DiscordとCloudflareの設定手順](docs/setup.md)を参照してください。ツールの導入と実行処理は[mise.toml](mise.toml)で管理します。Go・Node.js・Wranglerのバージョンと、公開から7日間の待機期間もここで指定します。

miseでツールを導入した後、`hooks:install`でGit hooksを有効にします。Git 2.54以上とGitHub CLI、`gh-actions-lock`拡張が必要です。

ローカルでは`.dev.vars.example`を元に認証情報を用意し、ローカルD1へスキーマを適用します。`dev`はGoをWASMへビルドし、ローカルのWorkersランタイムで起動します。

| task | 用途 |
| --- | --- |
| `check` | Goの整形と静的検査 |
| `build` | WASMとWorkers用JavaScriptの生成 |
| `test` | Go単体テストとWorker結合テスト。事前に`build`を実行 |
| `audit` | govulncheckによるGo依存の脆弱性検査 |
| `check:actions` | GitHub Actionsの設定とlockfileの検査 |
| `check:all` | Git hooks用の全検査 |

pre-commitは`check`、pre-pushは`check:all`を実行します。GitHub Actionsではworkflowに検査の順序を記載します。結合テストは実際のWASMとテスト専用のローカルD1を使い、Discord APIはGoのHTTPサーバーへ差し替えます。

## 操作と保存

- テキストは改行を除いて30文字、最大3行です。空行やフォント未対応文字は受け付けません。
- 絵文字名は英数字・アンダースコアの2〜32文字です。
- プレビューの操作期限は30分です。操作した本人とサーバーを照合します。
- 登録には利用者とBotの絵文字作成権限が必要です。管理権限も利用者の権限確認に含めます。
- 登録結果が通信障害などで不明になった場合は自動再送しません。サーバーの絵文字一覧を確認してください。

D1には操作状態とプレビュー画像を保存します。revisionとstateを条件に更新し、別のWASMインスタンスから同時に操作されても二重登録を防ぎます。`migrations/0001_sessions.sql`はこのテーブルと期限のインデックスを作ります。

## 構成

Workerの入口はルートの`main.go`、処理とテストは`internal/`に置きます。HTTP処理・D1・Discord APIは`internal/app/`、フォントと描画処理は`internal/renderer/`です。結合テストは`internal/app/worker_test.go`に置きます。

Actionsはバージョンタグを使い、実行コミットを[actions.lock](.github/workflows/actions.lock)で固定します。[第三者ライセンス](THIRD_PARTY_NOTICES.md)も収録しています。
