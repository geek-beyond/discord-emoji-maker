<!-- Generated from wrangler.jsonc by the architecture task. Do not edit. -->

# Cloudflare構成図

[wrangler.jsonc](../wrangler.jsonc)から生成しています。更新方法と設定外の接続は[開発ガイド](../CONTRIBUTING.md#構成図)を参照してください。

```mermaid
flowchart LR
  subgraph cloudflare["Cloudflare"]
    worker["Workers: discord-emoji-maker"]
    endpoint["workers.dev"] --> worker
    worker -->|DB| d1_0["D1: discord-emoji-maker"]
    consumer_0["Queues: discord-emoji-maker-builds"] -->|consume| worker
    cron_0["Cron: 0 * * * * UTC"] --> worker
    worker -.-> logs["Workers Logs"]
    worker -.-> traces["Workers Traces"]
    secrets["Workers Secrets: DISCORD_APPLICATION_ID, DISCORD_PUBLIC_KEY, DISCORD_BOT_TOKEN"] -.-> worker
  end
```

図はトップレベルのWorker名、workers.dev、D1、Queuesのproducerとconsumer、Cron、Observability、必須Secrets名を対象にしています。設定された接続を示しており、実行時の呼び出し順や保存内容は表していません。環境別設定、Discord APIへの通信、Workers BuildsとEvent Subscriptionsは図の対象外です。
