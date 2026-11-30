# 検証フィクスチャ

`plan/fixtures/` は、**CIとローカルの健全性確認が実際に実行する**検証フィクスチャと検証器を置く場所です。説明のための例（`examples/`）やGoの試験入力（`testdata/`）とは違います。

## 性質

- 各サブディレクトリが**1つの検証**に対応し、`verify_*.py` とその入力・期待を持ちます。
- CI のワークフローと `tools/repository-health-check.sh` が**このパスを直接指名して実行**します。したがって、**ファイルを移動・改名すると、どのワークフローも失敗せず黙って実行されなくなります**。パスは変えません。
- フィクスチャを変更するときは、対応するワークフローの期待値と検証器を同じ変更で更新してください。

## 主な利用元

| 利用元 | 対象 |
| --- | --- |
| `tools/repository-health-check.sh` | `business-completion-claims` |
| `.github/workflows/action-surface-real-cli.yml` | `action-surface-cli` |
| `.github/workflows/construction-context-reference.yml` | `construction-context` |
| `.github/workflows/everything-data-cli-handoff.yml` | `crosslane-cli` |
| `.github/workflows/macro-m0-reference.yml` | `macro-m0` |
| `.github/workflows/tei-one-revision-capability.yml` | `capability-handoff` |

## 実行例

```bash
python3 -B plan/fixtures/business-completion-claims/verify_claim_requalification.py
```

`plan/` 全体の配置は[plan/README.md](../README.md)を参照してください。
