# 選択・版判定の一箇所化の確認（2026-12-16）

- 記録者: lead（P0-3 プラグイン基盤・構成管理側）
- HEAD: `e0fb6aaf6f`（branch `feat/p0-3-plugin-cli-matrix`、origin/main マージ後）
- 目的: #951/#1251 の「二重の依存解決器を作らないでください」「既存機構の活用・統合・純化」に対し、**選択（selection）と版（version）の判定が一箇所になっているか**を全grepで確認する。

## 1. 選択の判定（どの plugin をこの環境が選ぶか）

`internal` 配下で `range env.Plugins` を全grepした結果、6箇所が該当した。

| 箇所 | 判定 | 根拠 |
| --- | --- | --- |
| `internal/plugin/capability_scoped.go`（`SelectedRequirements`） | **唯一の規則** | 本サイクルで新設した展開規則。直接要求＋bundle 展開を返す |
| `internal/plugin/capability_scoped.go`（`DefinitionsSelectedBy`） | 統合済み | `SelectedRequirements` を経由する |
| `internal/plugin/resolve.go`（`ResolveEnvironment`） | 統合済み | 直接要求と bundle をキューへ積む（team が管理する解決の入口） |
| `internal/plugin/adoption.go`（`environmentSelection`） | **本サイク大家で修正** | bundle-blind だったため `SelectedRequirements` 経由に変更 |
| `internal/standardcomponent/resolve.go`（`associatePlugin`） | **本サイクで修正** | 同上 |
| `internal/plugin/management/inventory.go`（`direct`） | **対象外（意図的）** | コメントが「directly or through the resolver」と明記。行の集合は `resolvedIDs`（bundle 展開込み）と合算される |
| `internal/operations/plugin_plan.go` | **対象外（fallback）** | `ResolveEnvironmentScoped` が失敗したときの予備経路。新しい質問をする経路ではない |
| `tools/reference-plugin-build-supply/stage3.go` | **対象外（参照ツール）** | 製品コードではない |

**結論**: 製品コードの selection は `Catalog.SelectedRequirements` 一箇所。

## 2. 版の判定（version の互換）

`CompatibleMajor` は **`internal/plugin/model.go:206` の一箇所**で定義され、19箇所の呼び出しがすべてそれを通る。

`internal/plugin/adoption.go` の `majorOf` は `ParseVersion` の第一成分を読む薄い wrapper で:
- 定義1箇所・呼び出し1箇所
- 版の解釈は `ParseVersion` に委ねている（第二の解釈を持たない）

**結論**: 版の互換判定も一箇所。

## 3. したがって

「二重の依存解決器」は**本サイクルの2件の修正後、製品コードに存在しない**。残る2件（inventory の direct-only・plugin_plan の fallback）は意図的であり、それぞれコメントまたは文書で区別されている。

## 4. この確認が確認していないこと

- `internal/environment` 側が selection を別に解釈していないか（`environment.Environment` の型定義のみ確認）
- `internal/buildintent`・`internal/deployment` 等、plugin 外部からの selection 参照
- MCP・Studio・DSL シェル入口が同じ規則を使っているか（各adapter の個別確認は未実施）
- 実 Provider の実呼出し（#1251）・適用（#2550）

## 5. 次の高価値な課題

1. **#951 の判断待ち**: `language-plugin` / `operator` / `test-diagnostic` の
   契約採用。`CapabilityKinds` は7値のまま。
2. **#1251**: 選択済み Provider の実呼出し縦断（CLI/Studio 二Consumer）。
3. **#2550**: 交換の適用入口。
4. MCP/Studio 入口が `SelectedRequirements` と同等の選択を見ているかの確認。