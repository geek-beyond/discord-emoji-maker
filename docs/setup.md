# DiscordとCloudflareのセットアップ

このリポジトリの初回設定では、Discordの3項目のSecret登録、`/emoji`のグローバル登録、D1とWorkerの配置まで済んでいます。`.dev.vars`は削除済みです。最新コードの配置はWorkers Buildsから実施します。以下は再セットアップ用の手順です。

## 事前準備

リポジトリのルートで実行します。miseがGo・Node.js・Wranglerを導入し、Git hooksを有効にします。

```sh
mise trust
mise install
mise run hooks:install
```

Goは1.27.4、Node.jsは26.13.1、Wranglerは4.168.0を使います。検査は`mise run check:all`、ローカル起動は`mise run dev`です。

## 1. Discordアプリを作る

[Developer Portal](https://discord.com/developers/applications)の**New Application**からアプリを作ります。**General Information**の**Application ID**と**Public Key**を控え、**Bot → Reset Token**からBot Tokenを発行します。

`.dev.vars.example`を`.dev.vars`にコピーして、3項目を記入します。値はチャットやGitHubに貼らないでください。

```dotenv
DISCORD_APPLICATION_ID=Application ID
DISCORD_PUBLIC_KEY=Public Key
DISCORD_BOT_TOKEN=Bot Token
```

## 2. テスト用サーバーへ追加し、コマンドを登録する

**Installation**の**Guild Install**を有効にします。Scopesには`applications.commands`と`bot`、Bot権限には**Create Expressions**（`CREATE_GUILD_EXPRESSIONS`）を設定します。**Install Link**を開き、テスト用サーバーへ追加します。Privileged Gateway Intentsは不要です。

`/emoji`の定義をDiscord REST APIへグローバル登録します。次のコマンドは`.dev.vars`を読み込み、Bot Tokenをcurlの標準入力へ渡します。`.dev.vars`の値はシェルで読み込める形式にしてください。

```sh
(
  set -eu
  . ./.dev.vars
  curl --fail --silent --show-error --config - <<EOF
url = "https://discord.com/api/v10/applications/${DISCORD_APPLICATION_ID}/commands"
request = "POST"
header = "Authorization: Bot ${DISCORD_BOT_TOKEN}"
header = "Content-Type: application/json"
data = "{\"name\":\"emoji\",\"description\":\"テキストからサーバー絵文字を作成します\",\"type\":1,\"default_member_permissions\":\"8796093022208\",\"contexts\":[0],\"integration_types\":[0]}"
EOF
)
```

この操作は既存の別コマンドを削除しません。初回設定で登録済みなら再実行は不要です。登録用のCLIやAPIは追加せず、通常の操作はWorkerの`/interactions`で受け付けます。

## 3. CloudflareとD1を用意する

```sh
mise exec -- wrangler login
mise exec -- wrangler d1 create discord-emoji-maker
```

表示された`database_id`を`wrangler.jsonc`のD1設定へ追加します。新しいCloudflareアカウントへ配置する場合は、既存のIDを新しいDBのIDに置き換えてください。

Cloudflareダッシュボードで`discord-emoji-maker`という名前のWorkerを作成します。最初はHello Worldで構いません。

```sh
mise exec -- wrangler secret bulk .dev.vars
mise exec -- wrangler secret list --format json
```

登録と一覧取得が成功し、3項目の名前がそろっていることを確認してから`rm .dev.vars`で削除します。失敗した場合はファイルを残します。Runtime Secretsなので、Build variablesへの登録は不要です。

## 4. Workers Buildsへ接続する

PRをmainへマージした後、既存Workerの**Settings → Builds**で`geek-beyond/discord-emoji-maker`を接続します。

| 項目 | 設定 |
| --- | --- |
| Production branch | `main` |
| Root directory | `/` |
| Build command | 下記のコマンド |
| Deploy command | `PATH="$HOME/.local/bin:$PATH" mise run deploy` |

Build commandには次を設定します。miseのバージョンを固定して導入し、プロジェクトのツールと検査を実行します。

```sh
set -eu
curl -fsSL https://mise.run -o /tmp/install-mise.sh
MISE_VERSION=v2026.11.14 sh /tmp/install-mise.sh
export PATH="$HOME/.local/bin:$PATH"
mise trust
mise install
mise run ci:build
```

miseのインストーラーは配布バイナリのチェックサムを検証します。Go・Node.js・Wranglerのバージョンは`mise.toml`から取得するため、`GO_VERSION`・`NODE_VERSION`のBuild variablesは不要です。パッケージマネージャーのインストールコマンドも設定しません。

Wranglerの間接依存`ws`は、導入後に修正版8.23.0へ固定します。`mise run audit`でWranglerの実際のインストール内容とGoの依存を監査します。監査用のnpmファイルは一時ディレクトリに作り、処理後に削除します。

非productionブランチの自動配置は無効にします。別のD1・Discordアプリを用意した後で有効にしてください。mainへのpushで確認・migration・配置が実行され、コマンド登録は別操作です。

## 5. DiscordのEndpointを設定する

Workers BuildsでD1のmigrationとWorkerの配置が完了したら設定します。この環境のURLは`https://discord-emoji-maker.gtms.workers.dev`です。`/health`は`{"status":"ok"}`を返します。

Discordの**General Information → Interactions Endpoint URL**に設定します。

```text
https://discord-emoji-maker.gtms.workers.dev/interactions
```

別アカウントへ配置した場合は、自分のworkers.devサブドメインに置き換えます。保存時の署名付きPINGで検証されます。保存できなければ、SecretのApplication ID・Public KeyとURLを確認してください。

コマンドの既定権限は`CREATE_GUILD_EXPRESSIONS`です。管理権限だけを持つ利用者に表示されない場合は作成権限も付与するか、サーバーの連携サービスからコマンド権限を設定します。`/emoji`で入力・色指定・登録を確認してください。

## 運用設定

`wrangler.jsonc`でLogsの保存・起動ログ・100%サンプリングを設定し、Tracesと問題検出は無効、エクスポート先は空にしています。プレースメントはデフォルト（`off`）、互換性フラグは空、Cacheは無効です。

## 参考

- [Discord公式のアプリ作成手順](https://docs.discord.com/developers/quick-start/getting-started)
- [Workers Buildsの設定](https://developers.cloudflare.com/workers/ci-cd/builds/configuration/)
- [mise公式の導入手順](https://mise.jdx.dev/installing-mise.html)
- [Workers Buildsのバージョン指定](https://developers.cloudflare.com/workers/ci-cd/builds/build-image/)
- [Workflow dependency lockfiles](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles)
