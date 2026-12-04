# DiscordとCloudflareのセットアップ

既存環境ではDiscordの3項目のSecret登録、`/emoji`のグローバル登録、D1とWorkerの作成まで済んでいます。`.dev.vars`は削除済みです。最新コードの配置はWorkers Buildsから実施します。以下は再セットアップ用の手順です。

## 事前準備

miseでリポジトリの設定を信頼し、[mise.toml](../mise.toml)に指定したGo・Node.js・Wranglerを導入します。`hooks:install`でGit hooksを有効にします。

検査は`check:all`、ローカル起動は`dev`です。`build`でWASMとWorkers用JavaScriptを生成した後、`test`でGo単体テストとWorker結合テストを実行できます。

## 1. Discordアプリを作る

[Developer Portal](https://discord.com/developers/applications)の**New Application**からアプリを作ります。**General Information**のApplication IDとPublic Keyを控え、**Bot → Reset Token**からBot Tokenを発行します。

`.dev.vars.example`を`.dev.vars`にコピーして、次の3項目を記入します。値はチャットやGitHubに貼らないでください。

| 項目 | 値 |
| --- | --- |
| `DISCORD_APPLICATION_ID` | Application ID |
| `DISCORD_PUBLIC_KEY` | Public Key |
| `DISCORD_BOT_TOKEN` | Bot Token |

## 2. サーバーへ追加し、コマンドを登録する

**Installation**のGuild Installを有効にします。Scopesには`applications.commands`と`bot`、Bot権限にはCreate Expressionsを設定します。Install Linkを開き、利用するサーバーへ追加します。Privileged Gateway Intentsは不要です。

DiscordのApplication Commands APIで、`emoji`をグローバル登録し、次のサブコマンドを追加します。どちらも種類はSubcommandで、引数は不要です。Guild Installとサーバー内での利用だけを有効にします。既存の`emoji`を個別に更新し、別のコマンドを削除しないでください。

| サブコマンド | 説明 |
| --- | --- |
| `create` | テキストからサーバー絵文字を作成します |
| `help` | 絵文字Botの使い方を表示します |

既存環境ではサブコマンドのない`/emoji`を登録済みです。対応コードを配置してから、サブコマンドを含む定義へ更新します。`/emoji help`を全メンバーへ表示できるよう、`emoji`の既定のメンバー権限制限を解除してください。APIの更新では、以前の制限が残らないよう`default_member_permissions`を明示的に`null`へ変更します。`/emoji create`の実行権限はBot側で確認します。

## 3. CloudflareとD1を用意する

WranglerでCloudflareへ認証し、D1を作成します。表示されたdatabase IDを`wrangler.jsonc`へ設定します。別アカウントへ配置する場合は、既存のIDを新しいDBのIDに置き換えます。

Cloudflareダッシュボードで`discord-emoji-maker`という名前のWorkerを作成します。最初はHello Worldで構いません。

`.dev.vars`の3項目をWorkers Secretsへ登録します。登録と一覧取得が成功し、3項目の名前がそろっていることを確認してから、ローカルの`.dev.vars`を削除します。失敗した場合はファイルを残します。Runtime SecretsなのでBuild variablesへの登録は不要です。

## 4. Workers Buildsへ接続する

PRをmainへマージした後、既存Workerの**Settings → Builds**でリポジトリを接続します。

| 項目 | 設定 |
| --- | --- |
| Repository | `geek-beyond/discord-emoji-maker` |
| Production branch | `main` |
| Root directory | `/` |

Build環境ではmiseを導入せず、Go・Node.jsのバージョンをBuild variablesで指定します。バージョンは`mise.toml`に合わせます。

Build commandで`build` taskと同じWASMとWorkers用JavaScriptの生成処理を実行します。Deploy commandではD1のmigration適用後にWranglerでWorkerを配置します。Wranglerからのカスタムビルドは実行しません。ローカルの`dev`は起動前に`build`を実行します。検査はGitHub Actionsのworkflowで管理します。

ローカルとGitHub Actionsでは、miseで導入するWranglerの間接依存`ws`を修正版8.23.0へ固定します。`audit`ではgovulncheckでGoの依存を監査します。

非productionブランチの自動配置は無効にします。別のD1・Discordアプリを用意した後で有効にしてください。コマンド登録は配置とは別の初回操作です。

## 5. DiscordのEndpointを設定する

Workerの配置が完了したら、Discordの**General Information → Interactions Endpoint URL**に`https://discord-emoji-maker.gtms.workers.dev/interactions`を設定します。別アカウントへ配置した場合は、自分のworkers.devサブドメインに置き換えます。

保存時の署名付きPINGで検証されます。保存できなければ、SecretsのApplication ID・Public KeyとURLを確認してください。稼働確認用の`/health`は正常時にstatusがokのJSONを返します。

`/emoji create`で入力・色選択・登録を確認してください。`/emoji help`は絵文字作成権限がないメンバーでも案内を読めることを確認します。コマンドが表示されない場合は、サーバーの連携サービスからコマンドの利用権限を確認してください。

## 運用設定

`wrangler.jsonc`でLogsとTracesの保存・100%サンプリング、起動ログを設定しています。問題検出は無効、エクスポート先は空にしています。プレースメントはデフォルト、互換性フラグは空、Cacheは無効です。

## 参考

- [Discord公式のアプリ作成手順](https://docs.discord.com/developers/quick-start/getting-started)
- [Workers Buildsの設定](https://developers.cloudflare.com/workers/ci-cd/builds/configuration/)
- [mise公式の導入手順](https://mise.jdx.dev/installing-mise.html)
- [Workflow dependency lockfiles](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles)
