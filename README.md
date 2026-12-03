# Discord Emoji Maker

Discordの`/emoji`からテキストを入力し、128×128の透過PNGを生成してサーバー絵文字に登録するBotです。文字色・縁色のパレット、HEX入力、手動改行、文字サイズの自動調整、本人だけに見えるプレビューに対応しています。

Cloudflare Workers上でGo WASMを実行します。署名検証・入力検証・権限確認・Discordの画面構築・画像生成はGo、Workers・D1・Discord RESTとの接続はTypeScriptです。画像アップロード、ステッカー、アニメーション、Activitiesは扱いません。

## セットアップ

[Discordアプリ作成・Cloudflareへの配置手順](docs/setup.md)を参照してください。認証情報は一時的な`.dev.vars`からWorkersのSecretsへ登録し、登録後にファイルを削除します。

```sh
mise trust
mise install node pnpm go actionlint ghalint aqua:zizmorcore/zizmor
pnpm install --frozen-lockfile
bash scripts/git-hooks/install.sh
pnpm check:all
```

Git hooksの利用にはGit 2.54以上、Actionsのlockfile検証には`gh actions-lock`が必要です。GitHub CLIで認証し、拡張がなければ`gh extension install github/gh-actions-lock --pin v0.5.1`で導入します。

## 開発

```sh
cp .dev.vars.example .dev.vars
# .dev.varsにDiscordの設定を記入する。
pnpm exec wrangler d1 migrations apply DB --local
pnpm dev
```

- テキストは改行を除いて30文字、最大3行です。空行やフォント未対応文字は受け付けません。
- 絵文字名は英数字・アンダースコアの2〜32文字です。
- プレビューの操作期限は30分です。操作した本人とサーバーを照合します。
- 登録には利用者とBotの絵文字作成権限が必要です。管理権限も利用者の権限確認に含めます。
- 登録結果が通信障害などで不明になった場合は自動再送しません。サーバーの絵文字一覧を確認してください。

pre-commitは静的検査、pre-pushとGitHub Actionsは`pnpm check:all`を実行します。`pnpm check:all`はGo・TypeScript・画像生成・Workerの結合確認、依存の脆弱性検査、Actionsの検査を含みます。Workerの結合確認ではDiscord APIをモックに置き換えます。

依存の待機期間は`minimumReleaseAge: 10080`（7日）です。Actionsはバージョンタグを使い、実行コミットを[actions.lock](.github/workflows/actions.lock)で固定します。更新時は`gh actions-lock`を実行して差分を確認してください。

[CPU Timeの比較記録](benchmarks/README.md)と[第三者ライセンス](THIRD_PARTY_NOTICES.md)も収録しています。無料プランでの運用を想定していますが、10ms超過の継続的な許容を保証するものではありません。
