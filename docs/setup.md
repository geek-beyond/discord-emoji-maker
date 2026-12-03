# DiscordとCloudflareのセットアップ

このリポジトリの初回設定では、Discordの3項目のSecret登録、`/emoji`のグローバル登録、D1作成とWorkerの初回配置まで済んでいます。`.dev.vars`は登録後に削除済みです。以下は再セットアップ用の手順です。

## 1. Discordアプリを作る

1. [Developer Portal](https://discord.com/developers/applications)で**New Application**を押し、アプリを作成します。
2. **General Information**の**Application ID**と**Public Key**を控えます。
3. **Bot → Reset Token**でBot Tokenを発行します。
4. プロジェクト直下で`.dev.vars.example`を`.dev.vars`にコピーし、3項目を記入します。

```dotenv
DISCORD_APPLICATION_ID=Application ID
DISCORD_PUBLIC_KEY=Public Key
DISCORD_BOT_TOKEN=Bot Token
```

Bot TokenはチャットやGitHubに貼らないでください。`.dev.vars`はGit管理対象外です。Public KeyとApplication IDは公開情報です。

## 2. テスト用サーバーへ追加する

1. **Installation → Installation Contexts**で**Guild Install**を有効にします。
2. **Default Install Settings → Guild Install**のScopesに`applications.commands`と`bot`を追加します。
3. Bot権限に**Create Expressions**（`CREATE_GUILD_EXPRESSIONS`）を追加します。
4. **Install Link**をブラウザで開き、テスト用サーバーに追加します。

Gateway接続を使わないため、Privileged Gateway Intentsの有効化は不要です。サーバーのBotロールにも絵文字の作成権限があることを確認してください。

## 3. 公開設定とD1を用意する

`.dev.vars`はローカル用で、Cloudflareへは自動送信されません。

1. `pnpm exec wrangler login`でCloudflareに認証します。
2. 次のコマンドでD1を作成します。

```sh
pnpm exec wrangler d1 create discord-emoji-maker
```

表示された`database_id`を`wrangler.jsonc`の`d1_databases[0]`に追加します。D1の設定変更もGitHubへコミットします。Discordの認証情報は記入しません。

## 4. Cloudflare Workerを作る

Cloudflareダッシュボードの**Workers & Pages**で、名前が`discord-emoji-maker`のWorkerを作成します。最初はHello Worldで構いません。

作成したWorkerへ、`.dev.vars`の3項目をすべてSecretsとして登録します。

```sh
pnpm exec wrangler secret bulk .dev.vars
pnpm exec wrangler secret list
```

一覧に`DISCORD_APPLICATION_ID`・`DISCORD_PUBLIC_KEY`・`DISCORD_BOT_TOKEN`があることを確認します。RuntimeのSecretsであり、Build variablesへの登録は不要です。

手順6のコマンド登録も済ませたら、`.dev.vars`を削除します。ローカル開発で再び必要になった場合だけ、一時的に作成してください。

D1のスキーマを適用し、最初のWorkerを配置します。

```sh
pnpm exec wrangler d1 migrations apply DB --remote
pnpm run deploy
```

公開URLの`/health`が`{"status":"ok"}`を返すことを確認します。Workerの名前は`wrangler.jsonc`の`name`と一致させてください。

この環境のWorkerは`https://discord-emoji-maker.gtms.workers.dev`です。

## 5. Interactions Endpointを設定する

Discordの**General Information → Interactions Endpoint URL**に、次のURLを設定します。

```text
https://discord-emoji-maker.<あなたのサブドメイン>.workers.dev/interactions
```

保存時にDiscordが署名付きPINGを送ります。保存できなければ、Application ID・Public Key・配置先URLを確認してください。このBotは不正署名に401を返します。

## 6. /emojiを登録する

Discordの**ユーザー設定 → 詳細設定 → 開発者モード**を有効にし、テストサーバーを右クリックしてサーバーIDをコピーします。

```sh
pnpm register:command --guild=サーバーID
```

最初はサーバー単位で確認してください。公開時は`pnpm register:command --global`でグローバル登録できます。`.dev.vars`を削除する前に実行してください。登録処理は既存の別コマンドを削除しません。サーバー版とグローバル版を同時登録すると重複表示されることがあるため、移行時はサーバー版をDiscord APIで削除してください。

コマンドの既定権限は`CREATE_GUILD_EXPRESSIONS`です。管理権限だけを持つ利用者にコマンドが表示されない場合は、作成権限も付与するか、サーバーの**連携サービス**からコマンド権限を設定してください。

`/emoji`で入力し、プレビューの文字色・縁色・HEX指定を試してから登録します。操作期限は30分です。

## 7. Workers Buildsへ接続する

PRをmainへマージした後、Workerの**Settings → Builds**から`geek-beyond/discord-emoji-maker`を接続します。

| 項目                         | 設定                                                                    |
| ---------------------------- | ----------------------------------------------------------------------- |
| Production branch            | `main`                                                                  |
| Root directory               | リポジトリ直下                                                          |
| Build command                | `pnpm check && pnpm test && pnpm run audit`                             |
| Deploy command               | `pnpm exec wrangler d1 migrations apply DB --remote && pnpm run deploy` |
| Build variable: NODE_VERSION | `26.13.1`                                                               |
| Build variable: GO_VERSION   | `1.27.4`                                                                |
| pnpm                         | `package.json`の`pnpm@12.17.0`                                          |

依存はlockfileどおりにインストールします。手動のインストールコマンドを設定する場合は`pnpm install --frozen-lockfile`を使います。非productionブランチの自動配置は無効にし、別途D1・Discordアプリを用意した後で有効にしてください。

以降のmainへのpushで、確認・migration・配置が実行されます。Discordコマンドの登録は別操作です。

## 参考

- [Discord公式のアプリ作成手順](https://docs.discord.com/developers/quick-start/getting-started)
- [Workers Buildsの設定](https://developers.cloudflare.com/workers/ci-cd/builds/configuration/)
- [Workers Buildsのバージョン指定](https://developers.cloudflare.com/workers/ci-cd/builds/build-image/)
- [Workflow dependency lockfiles](https://docs.github.com/en/actions/concepts/security/workflow-dependency-lockfiles)

## Wranglerで管理する運用設定

Logsは起動ログ込みで保存し、サンプリングは100%です。Tracesと問題検出は無効、テレメトリのエクスポート先は空にしています。プレースメントはデフォルト（`off`）、互換性フラグは空、Cacheは無効です。これらは`wrangler.jsonc`に明示し、配置時に反映します。
