# 開発ガイド

## セットアップ

ツールの導入とtaskの用途・実行処理は[mise.toml](mise.toml)で管理します。Go・Node.js・Wrangler・golangci-lint・go-arch-lintのバージョンと、公開から7日間の待機期間もここで指定します。

miseでツールを導入した後、`hooks:install`でGit hooksを有効にします。Git 2.54以上とGitHub CLI、`gh-actions-lock`拡張が必要です。

ローカルでは`.dev.vars.example`を元に認証情報を用意し、ローカルD1へスキーマを適用してから`dev`で起動します。

`check`はgofmtと、WASM・ホスト環境それぞれのgolangci-lint（govetを含む）、go-arch-lintによる依存構造の検査を実行します。関数とメソッドの名前は操作を表すものとし、`Fetch`や`Request`で始まる宣言は命名検査で検出します。

pre-commitは`check`、pre-pushは`check:all`を実行します。GitHub Actionsではworkflowに検査の順序を記載します。結合テストは実際のWASMとテスト専用のローカルD1を使い、Discord APIはGoのHTTPサーバーへ差し替えます。

単体テストではmimicで生成したモックを使います。`Store`や`DiscordAPI`のインターフェースを変更したら、`internal/bot`パッケージのGo生成ディレクティブでモックを再生成します。

## 実装と保存

Cloudflare Workers上で[workers-go](https://github.com/syumai/workers-go)を使い、HTTP処理・署名検証・権限確認・画面構築・画像生成・D1保存・Discord REST呼び出しをGoで実装しています。Workers用JavaScriptはビルド時に生成します。画像アップロード、ステッカー、アニメーション、Activitiesは扱いません。

D1には操作状態とプレビュー画像を保存します。revisionとstateを条件に更新し、別のWASMインスタンスから同時に操作されても二重登録を防ぎます。`migrations/0001_sessions.sql`はこのテーブルと期限のインデックスを作ります。

## CI

Actionsはバージョンタグを使い、実行コミットを[actions.lock](.github/workflows/actions.lock)で固定します。

### 構成図

[Cloudflare構成図](docs/architecture.md)は、`wrangler.jsonc`から`architecture` taskで生成します。Goの生成ディレクティブを使っており、設定変更後はこのtaskで図を更新してください。生成ファイルは直接編集しません。

CIも同じtaskを実行し、同一リポジトリ内のPRでは生成結果に差分がある場合だけPRブランチへ自動コミットします。更新前にPRの先端コミットを確認し、別の更新があれば書き込みません。自動コミット後はCIを再実行します。forkとDependabotのPRでは自動コミットせず、`architecture` taskで生成してPRへ含めます。

図はトップレベルのD1、Queues、Cron、Observability、必須Secrets名など、設定から確認できる構成を表示します。DiscordのInteractionsとREST APIへの通信、Workers BuildsのデプロイとEvent Subscriptionsは`wrangler.jsonc`外のため含めません。Workers BuildsからQueueへの接続は[デプロイ時のコマンド同期](#デプロイ時のコマンド同期)を参照してください。

自動コミットにはGitHub Actionsの`contents: write`、CIの再実行には`actions: write`を使用します。ブランチのルールセットでActionsからの書き込みが禁止されている場合は、`architecture` taskで更新してPRへ含めてください。

### Discord UIモック

GitHub Actionsの専用jobでGoの生成ツールを実行し、応答JSONと生成画像を[Discord Components](https://discord-components.js.org/)で描画したHTMLを生成します。
Goの生成コードとHTMLテンプレートは`tools/ui-preview/`に置いています。出力先は`build/ui-preview/index.html`です。ブラウザで開いて表示を確認できます。

GitHub ActionsではCI実行画面のArtifactsから`index.html`を開いてプレビューを確認します。保存期間は14日です。描画ライブラリと画像はHTMLに埋め込まれており、閲覧時のネット接続は不要です。フォームは「開く」から表示できます。入力や選択欄を操作してもBotの処理は実行されません。非公式ライブラリによる再現のため、Discord実機の表示とは差があります。

同じリポジトリ内のPRでは、CIがプレビューへのリンクをstickyコメントとして投稿し、更新のたびに同じコメントを上書きします。forkとDependabotのPRではコメントせず、ActionsのArtifactsから確認します。

## デプロイ時のコマンド同期

Workers Buildsの`build.succeeded`イベントをQueueで受信し、Discordのグローバルコマンド`emoji`を同期します。対象は`geek-beyond/discord-emoji-maker`のmainブランチと`discord-emoji-maker` Workerです。現在の定義と差分がある場合だけ更新し、他のコマンドは保持します。既定のメンバー権限は解除し、Guild Installとサーバー内での利用に限定します。

初回はCloudflare Queuesに`discord-emoji-maker-builds`を作成し、Event SubscriptionsでソースにWorkers Builds、対象Workerに`discord-emoji-maker`、イベントに`build.succeeded`を指定します。consumerと再試行設定は`wrangler.jsonc`で管理します。DiscordのApplication IDとBot Tokenは既存のWorkers Secretsを使用します。

Workers Buildsのproduction branchはmain、非productionブランチの自動配置は無効にします。Deploy commandが本番配置を完了してから正常終了する設定を維持してください。イベントには本番配置を証明するIDがないため、この設定とイベント内のブランチ・Worker・成功イベントを組み合わせて判定します。

API失敗時は60秒後に最大10回再試行します。重複イベントは同期済みなら書き込みません。再試行上限到達後はメッセージが破棄されるため、Workers Logsで失敗を確認し、原因解消後に本番ビルドを再実行します。

初回配置後はDiscordで`/emoji new`と`/emoji help`の候補表示と実行を確認します。`help`は絵文字作成権限がないメンバーでも実行できることを確認します。

同期結果はWorkers Logsの`command synchronization completed`で確認します。`definition updated`はDiscordへの更新成功、`definition unchanged`は取得した定義が一致したことを示します。対象外イベントは`command synchronization skipped`として記録します。
