# 検証フィクスチャ（`plan/fixtures/`）

`plan/fixtures/` は、**CIとローカルの健全性確認が実際に実行する**検証フィクスチャと検証器を置く場所です。説明のための例（`examples/`）やGoの試験入力（`testdata/`）とは違います。

## 性質

- 各サブディレクトリが**1つの検証**に対応し、`verify_*.py`・`check_*.py`・`test_*.py` などの検証器と、その入力・期待を持ちます。
- CI のワークフローと `tools/repository-health-check.sh` が**このパスを直接指名して実行**します。したがって、**ファイルを移動・改名すると、どのワークフローも失敗せず黙って実行されなくなります**。パスは変えません。
- フィクスチャを変更するときは、対応するワークフローの期待値と検証器を同じ変更で更新してください。

`plan/fixtures/business-completion-claims/verify_claim_requalification.py` の有無は、`tools/repository-health-check.sh`（`claim requalification synthetic fixture (R01-R17)` の段）が **パスを名前で指して**実行します。`tools/repository-architecture-check` も、この形の参照が実在することを検査します。

## フィクスチャ一覧

| フィクスチャ | 内容 |
| --- | --- |
| [`action-surface-cli/`](action-surface-cli/) | Action Surface の実CLI検証器 |
| [`business-completion-claims/`](business-completion-claims/) | 業務完了の主張の再資格付け（`repository-health-check.sh` が実行） |
| [`capability-handoff/`](capability-handoff/) | 能力の引き渡し（CLI面・公開経路の読み戻し） |
| [`construction-context/`](construction-context/) | Claim に相対的な根拠接合の合成 Reference |
| [`crosslane-cli/`](crosslane-cli/) | 横断CLIの成果物検証器 |
| [`data-operations/`](data-operations/) | 複数形キーの欠落を調べる probe |
| [`dsl-syntax-candidates/`](dsl-syntax-candidates/) | DSL構文候補の比較（2026-11-11）。[比較の記録](dsl-syntax-candidates/comparison_20261111.md) |
| [`everything-data-impact/`](everything-data-impact/) | 経路の開示と影響の検査 |
| [`everything-data-syntax/`](everything-data-syntax/) | 面の正規形の検証器 |
| [`facet-mapping/`](facet-mapping/) | facet-mapping fixture（#4351・#2497） |
| [`facet-structure/`](facet-structure/) | facet-structure fixture（#4352・#2495・#2544） |
| [`function-access-map/`](function-access-map/) | 明示的な写像・規則の足跡・SQLite読み取りの witness |
| [`function-build-unit/`](function-build-unit/) | 構築呼出しの検査 |
| [`function-edit-session/`](function-edit-session/) | 編集セッション・保存の合成・SQLite の保存境界 |
| [`function-pattern-ag/`](function-pattern-ag/) | 操作の適用可否と AG の検査 |
| [`headless-cli-join/`](headless-cli-join/) | ヘッドレスCLIの面の成果物を検証する |
| [`macro-command-boundary/`](macro-command-boundary/) | Command → effectcommit の四つの接合・結果資格反例（限定Go Characterization） |
| [`macro-m0/`](macro-m0/) | Macro M0：実CLIの標準操作・成果物を照合する限定 Reference |
| [`metric-aggregation/`](metric-aggregation/) | 指標集約の SQLite 検証器 |
| [`operation-surface-multi-mapping/`](operation-surface-multi-mapping/) | PM-M1：複数 Persistence 経路の標準 Operation 導出・実装世代の特性把握 |
| [`planning-cpm/`](planning-cpm/) | 計画構造（TA-02）の固定入力と手計算の独立 Expected（#4660）。CPM・資源直列化・循環拒否・WBS親子分離を `tools/reference-planning-cpm` が照合する |
| [`provider-read-witness/`](provider-read-witness/) | Provider 読み取りの witness |
| [`query-workbench-f0/`](query-workbench-f0/) | QX-16 合成 Query の Explain Reference（read-only） |
| [`rea-external-evidence/`](rea-external-evidence/) | REA 外部 Evidence 受領の実CLI検証（real-CLI verifier） |
| [`representation-binding/`](representation-binding/) | representation-binding fixture（#4353・#4133・#2506） |
| [`rmt-one-attempt/`](rmt-one-attempt/) | RMT の一回試行と検証効果の範囲（SQLite） |
| [`role-bootstrap/`](role-bootstrap/) | 役割の起動順序と回復の期待 |
| [`script-first-generic-projection/`](script-first-generic-projection/) | スクリプト優先の汎用投影の検証器 |
| [`sql-semantics-f0/`](sql-semantics-f0/) | SM-15 の Source・Schema 差分 |
| [`studio-open-world/`](studio-open-world/) | Studio の非同期資格境界・開かれた世界の提示 |

## 実行例

```bash
python3 -B plan/fixtures/business-completion-claims/verify_claim_requalification.py
```

`plan/` 全体の配置は[plan/README.md](../README.md)を参照してください。
