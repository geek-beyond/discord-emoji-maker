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

DiscordのApplication Commands APIで、次のスラッシュコマンドをグローバル登録します。コマンドは個別に追加・更新し、既存の別コマンドを削除しないでください。どちらもオプションは不要で、Guild Installとサーバー内での利用だけを有効にします。

| コマンド | 説明 | 既定のメンバー権限 |
| --- | --- | --- |
| `emoji` | テキストからサーバー絵文字を作成します | Create Guild Expressions |
| `help` | 絵文字Botの使い方を表示します | 制限なし |

既存環境では`/emoji`を登録済みです。`/help`は対応コードを配置してから追加し、既定のメンバー権限は未指定にします。`/help`を実行し、絵文字作成権限がないメンバーでも案内を読めることを確認してください。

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

コマンドの既定権限はCreate Guild Expressionsです。管理権限だけを持つ利用者に表示されない場合は作成権限も付与するか、サーバーの連携サービスからコマンド権限を設定します。`/emoji`で入力・色指定・登録を確認してください。

## 運用設定

`wrangler.jsonc`でLogsとTracesの保存・100%サンプリング、起動ログを設定しています。問題検出は無効、エクスポート先は空にしています。プレースメントはデフォルト、互換性フラグは空、Cacheは無効です。

## 参考

- [Discord公式のアプリ作成手順](https://docs.discord.com/developers/quick-start/getting-started)
- [Workers Buildsの設定](https://developers.cloudflare.com/workers/ci-cd/builds/configuration/)
- [mise公式の導入手順](https://mise.jdx.dev/installing-mise.html)
- [Workflow dependency lockfiles](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles)
