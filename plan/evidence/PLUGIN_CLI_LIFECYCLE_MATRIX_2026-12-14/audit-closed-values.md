# 閉じた語彙の検査監査（plugin-* コマンド）

- HEAD: `9c3a93865f`（branch `feat/p0-3-plugin-cli-matrix`。origin/main をマージ済み）
- 目的: 「閉じた語彙がCLI境界で検査されていない」欠陥クラスが、`plugin-*` コマンドの残りに無いことを確かめる。
- **委任の記録**: この監査は当初 `audit-closed-values` 子エージェントへ委任したが、**報告を返す前に失敗した**（`plan/evidence/.../audit-closed-values.md` を作らずに終了）。本節は私が引き取って実施した。子の出力は使っていない。

## 1. 語彙を持つ旗の全数

`cmd/tei/cli_contract_values.go` の `argumentValueSets` が plugin 系について宣言する閉じた値集合は、実測で次の2つだけである。

| コマンド | 旗 | 語彙の出所 | 検査の有無 | 根拠 |
| --- | --- | --- | --- | --- |
| `plugin-lock` | `-pin-generator` | `generatorPinTargets` | **あり** | `cli_contract_values.go` の `case "plugin-lock"`／実測で `bogus-target` → `requires go or c`・exit 2 |
| `plugin-plan` | `-action` | `operations.PlanActions()` | **あり** | `cli_contract_values.go` の `case "plugin-plan"`／実測で `bogus-action`、`operator` → `INVALID_ARGUMENT`・exit 2 |

**両方とも元から正しく検査されていた**（私が前ラウンドで実測）。欠陥は無かった。

## 2. ライブラリ側の語彙を持つ旗（広告されないものも含む）

| コマンド | 旗 | 語彙の出所 | 検査の有無 | 根拠 |
| --- | --- | --- | --- | --- |
| `plugin-catalog-search` | `-capability-kind` | `plugin.CapabilityKinds`（7値） | **あり（本PRで追加）** | `cli_plugin_catalog_search.go` の `CapabilityKind.Valid()` |
| `plugin-catalog-search` | `-runtime` | `plugin.RuntimeKinds`（2値） | **あり（本PRで追加）** | 同上 `RuntimeKind.Valid()` |
| `plugin-catalog-search` | `-permission-kind` | `permission.Kind*`（3値） | **あり（本PRで追加）** | 同上 `permissionKindAccepted()` |
| `plugin-candidate-set` | `-capability-kind` | `plugin.CapabilityKinds`（7値） | **あり（本PRで追加）** | `cli_plugin_candidate_set.go` |
| `plugin-candidate-set` | `-runtime` | — | **無い** | **`-runtime` を取らない**（旗そのものが無い） |

## 3. 語彙を持たない旗（検査の対象外）

次は閉じた語彙ではなく、パス・ID・鍵・真偽値・時刻である。**語彙検査の欠陥クラスに当たらない。**

- `plugin-resolve`: `-plugin-lock`, `-diagnostic-candidates`（真偽値）
- `plugin-inventory`: `-plugin`（ID）, `-diagnose`（真偽値）
- `plugin-package-verify` / `-adoption` / `-switch` / `-conformance` / `-materialize`: `-package` / `-signature` / `-trusted-key` / `-trusted-keys` / `-revocations`（パス・鍵）
- `plugin-dependency-closure` / `-dependency-coupling` / `-version-compatibility`: `-package`（SB-1バイト列）
- `plugin-package-sign` / `plugin-trust-directory` / `plugin-revocation-list` / `plugin-plan-recheck`: パス・鍵・時刻のみ（**旗を実測して確認**。`main.go` の dispatch で引数は `*packageSignPublisher`, `*packageSignKeyPath`, `*artifactOutDir`, `*packageSignSignedAt`, `*trustDirectoryFromPath`, `trustDirectoryEntries`, `*trustDirectoryAddedAt`, `revocationListKeys`, `*revocationListRevokedAt`, `*pluginPackageVerifyPath`）

**この4コマンドに語彙旗は無い**（実測: `main.go` の該当 dispatch 行を読んだ）。

## 4. 結論

**本PRの3修正の後、`plugin-*` コマンドに「閉じた語彙が未検査」の残りは無い。** 検査済みは §1 の2旗と §2 の4旗（うち3つは本PRで追加）、語彙を持たない旗は §3。

## 5. この監査が確認していないこと

- **`internal/plugin.SearchCatalog` を Go から直接呼ぶ利用者**は、依然として語彙外の語で空の結果を得る（§2 の修正は CLI 境界に置いたため）。これは意図的で、ライブラリ側の既存試験（不可能な連言）がそのまま通る。
- `permission.Kind` 以外の語彙（`plugin.ExternalScopes` や `notEstablished` の語）を使う旗が将来増えた場合、この監査の範囲外になる。**「いま語彙旗が無い」ことは「将来も増えない」ことの証明ではない。**
- 子エージェントの監査は失敗して出力が無く、**その内容を参照していない**。本節は私の実測とコード読解のみに基づく。
