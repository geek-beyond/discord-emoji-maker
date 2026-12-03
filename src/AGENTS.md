# Workers接続層

- TypeScriptはWorkers・Go WASM・D1・Discord RESTの接続を担当する。Botの検証・権限・画面・描画ロジックはGoへ置く。
- D1の条件付き更新で古い操作と二重登録を防ぐ。登録結果が不明な場合は自動再送しない。
- Discordのトークン、Webhook URL、入力本文をログへ出さない。
- 生成物は`build/`に置き、Gitへ追加しない。ベンチマーク用のエンドポイントは作らない。
