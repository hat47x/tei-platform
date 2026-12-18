# Lock 経路の選択判定監査（2026-12-16）

- 記録者: lead（P0-3 プラグイン基盤・構成管理側）
- HEAD: `845b5db8b5`（branch `feat/p0-3-plugin-cli-matrix`、origin/main マージ後）
- 目的: #951/#1251 の「二重の依存解決器を作らないでください」に対し、**Lock 経路**にも
  bundle-blind な選択述語が無いかを確認する。
- **委任の記録**: `oss-lock-path-audit` 子エージェントへ委任したが、報告もファイルも
  残さず終了した。本節は私が引き取って実施した（子の出力は使っていない）。

## 1. Lock 経路の選択の読み元

| 経路 | 選択の読み元 | 共有規則か独自か | 根拠 |
| --- | --- | --- | --- |
| `BuildLock` | `Catalog.ResolveEnvironment(env)` | **共有**（resolver の入口） | `internal/plugin/lock.go:60` |
| `ReissueLock` | `BuildLock` を再実行 | **共有**（間接） | `internal/plugin/lock.go:91` |
| `BuildLockScoped` | `Catalog.ResolveEnvironmentScoped(env)` → `DefinitionsSelectedBy` | **共有**（→ `SelectedRequirements`） | `internal/plugin/capability_scoped.go:51` |
| `ReissueLockScoped` | `c.BuildLockScoped` | **共有**（間接） | `internal/plugin/capability_scoped.go:105` |
| `UpdateRuntimeLockScoped` | `c.BuildLockScoped` | **共有**（間接） | `internal/plugin/capability_scoped.go:155` |
| `validatePluginLock` | 選択を読まない（形式・build trace の検査のみ） | 対象外 | `internal/plugin/lock.go:213` |
| `validateLockBuildTrace` | 選択を読まない | 対象外 | `internal/plugin/lock.go:184` |
| `cli_plugin_lock_write.go` | `Catalog.BuildLock` を呼ぶ | **共有**（間接） | CLI は own predicate を持たない |
| `cli_plugin_lock_status.go` | `Catalog.ResolveEnvironmentWithLock` / lock 封筒比較 | **共有** | CLI は own predicate を持たない |

**`Catalog.ResolveEnvironment`（`resolve.go:74-84`）が直接要求と bundle 展開の両方を
キューへ積む**ため、lock 経路は bundle を見る。

## 2. bundle 経由の選択が Lock へ載るか — **載る（実測）**

実バイナリで確認した。Workspace は **plugin を直接指定せず bundle だけを指名**し、
plugin は `plugins/` に宣言済み:

```text
environment development { bundle tei.std.auth ^1 }
bundle tei.std.auth v1.0.0 { plugin tei.auth.standard ^1 }
plugins/tei-auth-standard/1.0.0/plugin.tei  (database-provider database.auth, provider postgres)
```

`tei plugin-lock -workspace <ws>` の実測:

```json
ok = true
development: 1 plugins
    tei.auth.standard@1.0.0
```

**直接要求が一つも無いにもかかわらず、bundle 経由で選ばれた
`tei.auth.standard@1.0.0` が Lock に pin された。**

## 3. 独自述語が見つかったか — **なし**

`internal/plugin` 配下の `range env.Plugins` 全6箇所を改めて精査し:

- `capability_scoped.go`（`SelectedRequirements`）— 唯一の規則
- `capability_scoped.go`（`DefinitionsSelectedBy`）— 上記を経由
- `resolve.go`（`ResolveEnvironment`）— 直接要求＋bundle 展開
- `adoption.go` — 本サイクルで `SelectedRequirements` へ修正済み
- `standardcomponent/resolve.go` — 本サイクルで修正済み
- `management/inventory.go`（`direct`）— 意図的な direct-only（行の集合は
  resolvedIDs と合算）
- `operations/plugin_plan.go` — 予備経路
- `tools/reference-plugin-build-supply/stage3.go` — 参照ツール

**`CompatibleMajor` は `model.go:206` の一箇所。19箇所の呼び出しが通る。**

## 4. 全 Catalog 構成の確認（Bundles 落としの有無）

`SelectedRequirements` が bundle 展開するには `Catalog.Bundles` が必要である。
そこで **`plugin.Catalog{Plugins: …}` を Bundles 無しで組んでいないか** を
`internal/` 配下で全grepした。

**製品コードの11箇所すべてが `Bundles` を含む:**

| ファイル:行 |
| --- |
| `internal/index/index.go:277` |
| `internal/dependency/derive.go:60` |
| `internal/driver/header_detail_contract_query_environment.go:61` |
| `internal/execution/permissions.go:70` |
| `internal/driver/reference_contract_query_environment.go:94` |
| `internal/plugin/management/inventory.go:237` |
| `internal/operations/plugin_plan.go:496` |
| `internal/standardcomponent/resolve.go:982` |
| `internal/validation/validation.go:164` |
| （＋試験2件） |

`reference/runtime-packaging/workspace_probe*.go` に Bundles 無しの構成が2箇所
あるが、**参照ツールであり、かつその fixture は bundle を使わない**ため
bundle 落としの実害はない。

**結論**: 製品コードに `Catalog{Bundles}` 落としは無い。

## 5. したがって

選択・版判定は **製品コード全体で一箇所**:
- selection → `Catalog.SelectedRequirements`
- 版 → `Catalog.CompatibleMajor`

二重の依存解決器は、本サイクルの2件の修正により製品コードに存在しない。

## 6. この監査が確認していないこと

- `cli_plugin_lock_status.go` の封筒比較の全経路（lock の fingerprint drift 判定の
  枝葉）を一行ごとに追っていない
- `internal/environment` 側が selection を別に解釈していないか（型定義のみ確認）
- studiohost / DSL / 外部ハーネス経路（各adapter の個別確認は未実施）
- 実 Provider の実呼出し（#1251）・適用（#2550）
- 子エージェントの監査結果（存在しないため参照不能）

## 7. 次の高価値な課題

1. **#951 の判断待ち**: `language-plugin` / `operator` / `test-diagnostic` の
   契約採用。`CapabilityKinds` は7値のまま。
2. **#1251**: 選択済み Provider の実呼出し縦断。
3. **#2550**: 交換の適用入口。
4. studiohost / DSL 入口が同じ選択規則を見ているかの確認。