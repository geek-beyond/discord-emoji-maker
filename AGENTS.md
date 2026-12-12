# Agent Rules

- Cloudflare Workers上のGo WASMでDiscord絵文字Botを実装する。画像アップロード、ステッカー、アニメーション、Activitiesは対象外。
- Goはルートの単一`go.mod`で管理し、Workerの入口はルートの`main.go`、処理とテストは`internal/`に配置する。`cmd/`は作らない。用途ごとにGoモジュールを分けず、依存関係に応じてビルドする。
- ベンチマーク用の実装・設定・ログ・記録は一切追加しない。
- アプリケーションは`syumai/workers-go`を使ってGoで実装する。手書きのTypeScriptやWASM接続コードを追加せず、Workers接続用JavaScriptはビルド時の生成物とする。
- 開発・検査・ビルド・Git hooksとWranglerの導入はmiseで管理する。通常のmise操作の別名や、1つのtaskを呼ぶだけの中継taskは追加しない。`package.json`・npm/pnpmのlockfile・`.npmrc`・`scripts/`は作らず、初回だけのCloudflare操作をtaskへ増やさない。
- ツールと依存は公開から7日以上経過した安定版のうち、利用可能な最新を優先する。miseの`minimum_release_age = "7d"`とインストール時の`--min-release-age=7`で待機期間を指定し、推移的な依存の脆弱性も確認する。
- 依存の自動監査はgovulncheckを使い、npm auditや監査用npmファイルの生成処理は追加しない。
- Goの整形と静的検査にはgofmtとgo vetを使う。JavaScript/TypeScript用のlint・formatツールとpnpmは導入しない。Git hooksからCIと同じ検査を実行する。
- 結合テストは対象パッケージ内のGoテストに置き、`tests/`ディレクトリを作らない。Wrangler上の実際のWASMと隔離したローカルD1を使い、Discord APIはGoのHTTPサーバーへ差し替える。
- `.gitignore`のテンプレート生成には`gh ignore`を使う。
- Discordの認証情報はWorkers Secretsへ保存する。一時的な`.dev.vars`は登録成功を確認してから削除し、値をGit・ログ・チャットに残さない。
- Workersの運用設定はダッシュボードだけで変更せず、`wrangler.jsonc`に明示する。自動配置はWorkers Buildsを使う。
- PR本文の「判断事項」は必須とし、レビュアーに判断してほしいことと確認してほしいことを記載する。どちらもなければ「該当なし」と記載する。
- DiscordやWorkers Buildsの設定作業が変更に伴って必要な場合は、PR本文に手順を記載し、実施済みの作業と残作業を区別する。ドキュメントには操作手順とtask名だけを載せ、実行コマンドの本文は記載しない。
- ビルドはWASM向けの`build` taskへ統一する。CI専用の集約taskとローカル配置taskは作らない。CIの処理順はworkflowに記載する。
- 条件だけが異なるテストは、無理のない範囲で名前付きテーブル駆動テストにする。分岐やコールバックが増える場合は可読性を優先する。
- 作業を一段落させる前に、実際に読み込んで従ったスキルがあれば`skill-retrospective`を一度実行する。振り返り自身は対象外とし、改善根拠がなければ変更・報告は不要。ユーザーが不要と明示した場合は実行しない。
