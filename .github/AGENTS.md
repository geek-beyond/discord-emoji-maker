# GitHub Actions

- runnerは`ubuntu-26.04`に固定し、`ubuntu-latest`を使わない。
- lint・format・Go vet・build・Worker結合テスト・Goテスト・依存監査を、workflowの名前付きステップとして明示する。
- Actionsは完全なバージョンタグで参照し、SHAは`.github/workflows/actions.lock`で固定する。workflow内のSHA pinは不要。
- Actionsを追加・更新したら`gh actions-lock`でlockfileを更新し、検証する。推移的依存と脆弱性も確認する。
- CIとローカルGit hooksは同じmise tasksを使う。権限は最小限にし、checkoutの認証情報を残さない。
