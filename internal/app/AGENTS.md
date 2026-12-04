# HTTP・永続化・Discord API

- HTTP処理、D1への保存、Discord REST呼び出しはGoで実装する。Workers固有の接続はルートの`main.go`でworkers-goのAPIへ渡す。
- 非同期処理は`cloudflare.WaitUntil`へ渡し、リクエスト終了後も完了まで保持する。
- D1のrevisionとstateによる条件付き更新で、別インスタンスからの重複操作も防ぐ。
- Discord登録の結果が不明な場合は再登録できない状態を保つ。登録成功後の保存・表示失敗で再試行可能に戻さない。
- 署名は元のリクエスト本文で検証し、本文サイズ、Application ID、権限、所有者、サーバー、期限を確認する。
- 秘密情報、Webhook URL、入力本文、HTTPクライアントのエラー文字列をログへ残さない。

- 結合テストもこのパッケージの`*_test.go`へ置き、`tests/`ディレクトリを作らない。
- Worker結合テストは`mise run test:worker`で起動する。実際のWASMとテスト専用のローカルD1を使い、Discord APIだけをGoのHTTPサーバーへ差し替える。
- `mise run test:go`ではWorker結合テストを明示的にスキップする。テスト専用config・D1・認証情報を使い、実環境の設定を読み込まない。
