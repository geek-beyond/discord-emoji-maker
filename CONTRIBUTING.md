# 開発ガイド

## セットアップ

[DiscordとCloudflareの設定手順](docs/setup.md)を参照してください。ツールの導入とtaskの用途・実行処理は[mise.toml](mise.toml)で管理します。Go・Node.js・Wrangler・golangci-lint・go-arch-lintのバージョンと、公開から7日間の待機期間もここで指定します。

miseでツールを導入した後、`hooks:install`でGit hooksを有効にします。Git 2.54以上とGitHub CLI、`gh-actions-lock`拡張が必要です。

ローカルでは`.dev.vars.example`を元に認証情報を用意し、ローカルD1へスキーマを適用してから`dev`で起動します。

`check`はgofmtと、WASM・ホスト環境それぞれのgolangci-lint（govetを含む）、go-arch-lintによる依存構造の検査を実行します。

pre-commitは`check`、pre-pushは`check:all`を実行します。GitHub Actionsではworkflowに検査の順序を記載します。結合テストは実際のWASMとテスト専用のローカルD1を使い、Discord APIはGoのHTTPサーバーへ差し替えます。

## 実装と保存

Cloudflare Workers上で[workers-go](https://github.com/syumai/workers-go)を使い、HTTP処理・署名検証・権限確認・画面構築・画像生成・D1保存・Discord REST呼び出しをGoで実装しています。Workers用JavaScriptはビルド時に生成します。画像アップロード、ステッカー、アニメーション、Activitiesは扱いません。

D1には操作状態とプレビュー画像を保存します。revisionとstateを条件に更新し、別のWASMインスタンスから同時に操作されても二重登録を防ぎます。`migrations/0001_sessions.sql`はこのテーブルと期限のインデックスを作ります。

## CI

Actionsはバージョンタグを使い、実行コミットを[actions.lock](.github/workflows/actions.lock)で固定します。

### Discord UIモック

`ui:preview`で、Goの応答JSONと生成画像を[Discord Components](https://discord-components.js.org/)で描画したHTMLを生成します。
Goの生成コードは`tools/ui-preview/`、HTMLテンプレートは`.github/ui-preview/`に置いています。出力先は`build/ui-preview/index.html`です。ブラウザで開いて表示を確認できます。

GitHub ActionsではCI実行画面のArtifactsから`discord-ui-preview`をダウンロードし、展開した`index.html`を開きます。保存期間は14日です。描画ライブラリと画像はHTMLに埋め込まれており、閲覧時のネット接続は不要です。フォームは「開く」から表示できます。入力や選択欄を操作してもBotの処理は実行されません。非公式ライブラリによる再現のため、Discord実機の表示とは差があります。

同じリポジトリ内のPRでは、CIがダウンロードリンクをstickyコメントとして投稿し、更新のたびに同じコメントを上書きします。forkとDependabotのPRではコメントせず、ActionsのArtifactsから確認します。
