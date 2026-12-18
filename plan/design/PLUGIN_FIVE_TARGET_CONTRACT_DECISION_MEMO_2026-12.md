# 五対象プラグイン契約の判断材料（2026-12）

- **状態: 判断材料（未決）。本稿は何も決定しない。** 決定するのは #951 である。
- **対象**: Language Plugin・Operator Contract/Provider・Data Provider・Target Generator・横断 Plugin を、一つの共通基盤で扱うか、別の軸として扱うか。
- **根拠**: すべて `origin/main` の実バイナリとコードで実測した。[実測記録](../evidence/PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14/README.md)（Issue #8783・Draft PR #8784）。
- **関連**: #951、#1251、#1016、#988、#1018、#943、#1121、#2550、#4225、#3267

## 1. いまの状態（実測）

`plugin-inventory` の `roles[]` を実バイナリから読んだ結果、**五対象のうちプラグイン契約として表せているのは一つだけ**だった。

| 管理対象 | `status` | `capabilityKinds` |
| --- | --- | --- |
| `language-plugin` | `role-contract-not-adopted` | （空） |
| `operator` | `role-contract-not-adopted` | （空） |
| `test-diagnostic` | `role-contract-not-adopted` | （空） |
| `target-generator` | `build-input-axis` | （空） |
| `data-provider` | `represented` | `database-provider`, `contract-query-executor` |

`plugin.CapabilityKinds` は**閉じた7値**（deployment-executor・observation-provider・evidence-provider・database-provider・contract-query-executor・migration-provider・editor-intelligence）で、上の三つの未採用対象は入っていない。`TestRoleTableDoesNotInventContractKinds` が「第二の Capability enum を作らない」ことを固定している。

**どれも「TEI ができない」わけではない。** 選択の経路が四つに分かれている。

| 対象 | 選択・生成の機構 | `internal/plugin` を使うか | Lock に固定が在るか |
| --- | --- | --- | --- |
| Data Provider・配備・観測・根拠・移行・editor | `plugin.ResolveEnvironment`（`CapabilityKinds`） | — | **在る**（`plugins[]`） |
| Target Generator | `targetgen.Resolve`、ピンは `cmd/tei/cli_target_shared_lock.go` が照合 | パッケージは使わない | **在る**（`generationInputs[]` の `generator-executable`） |
| Operator | `validationeval.ResolveImplementations` / `BuiltinImplementations()` | **使わない**（import は `core`・`semantic`・`numberwithin`） | **無い** |
| Language | `workspace.resolveAuthoringLanguages`（`loader.go` が呼ぶ） | **使わない**（`tei/internal` の import が無い） | **無い** |

Lock が受理する `GenerationInputKind` は **4つだけ**（`authoring`・`target-contract`・`go-target`・`generator-executable`）。**operator 用・authoring-language 用の kind は無い**（`internal/plugin/lock_codegen.go`）。

**したがって共通基盤が「共通」でない具体的な形は、Operator と Language が plugin の Inventory・Lock・Catalog に現れないことである。**

## 2. 選択肢

### 選択肢A: `CapabilityKind` を増やして一本化する

`language-plugin`・`operator`・`test-diagnostic` を `plugin.CapabilityKinds` に加え、それぞれの選択を `plugin.ResolveEnvironment` の配下へ移す。

- 変わるもの: `internal/plugin/model.go` の7値→10値、`roles.go` の status、Inventory の行、`plugin-lock` の対象、`CapabilityKind.Valid()` の受理集合。
- 落ちる試験: `TestRoleTableDoesNotInventContractKinds`（表が未採用を前提にしている）、`TestRoleTableKeepsUnrepresentedTargetsOut`、`TestPluginLifecycleMatrixAtTheCLI`（未採用状態を期待値にしている）、`TestUnadoptedRolesNameWhereTheChoiceActuallyHappens`。
- 必要な追加作業: `validationeval.BuiltinImplementations()` の選択を plugin Catalog へ載せる橋渡し、`workspace.resolveAuthoringLanguages` を Catalog 由来にする（または Catalog に言語宣言を写す）、Lock に operator/言語の pin kind を足す（形式版の更新）。
- **危険**: 「型カテゴリの一致」を「業務意味の適合」と取り違える余地が増える（`internal/plugin` の doc が繰り返し警告している点）。また 7値は「閉じていること」自体が検査されているため、増やすと `Valid` の受理集合と利用者の期待が同時に動く。

### 選択肢B: `CapabilityKind` は増やさず、別軸として Inventory と Lock に載せる

二つの enum を混ぜず、**「プラグイン契約の外にある選択」であることを保ったまま**、Inventory の投影と Lock の固定に載せる（例: `roles[]` の status は `role-contract-not-adopted` のまま、`selectionPaths[]` のような別欄に機構・選択された実装・指紋を出す）。

- 変わるもの: `plugin-inventory` の結果形（**後方互換の追加欄**）、`plugin-lock` の形式（operator/言語の pin kind を**別 kind として**足す。`CapabilityKind` は増やさない）。
- 落ちる試験: 追加欄を固定する新試験が必要。既存の未採用前提の試験は**通ったまま**。
- **利点**: `TestRoleTableDoesNotInventContractKinds` の制約と両立する。閉じた enum を増やさない。
- **欠点**: 「五対象が同じ形で見える」わけではない。利用者は二つの欄を読む必要がある。

### 選択肢C: いまのまま（四経路を文書で正として固定する）

`plugin-resolve`/`plugin-inventory` を plugin 系の正とし、Operator/Language はそれぞれの機構で選ぶことを文書で明示する（本 PR が role note に機構名を足したのはこの方向の一部）。

- 変わるもの: 文書のみ。
- **利点**: 追加の実装リスクが無い。既存の試験はすべて通る。
- **欠点**: 「共通基盤」という言葉が指す範囲を、実質「plugin 契約に入る三対象＋別軸二つ」に読み替えることになる。**P0-3 の完了条件の書き換えが必要**。

## 3. 参考: 各選択肢で「完成」と言える条件

| 選択肢 | 完成と言える条件 |
| --- | --- |
| A | 10値の `CapabilityKind` で三対象が Inventory/Lock/Resolve に出て、業務意味の適合が別途検査される |
| B | Inventory と Lock に別軸の欄が在り、Operator/Language の選択と指紋が読め、`CapabilityKinds` は7値のまま |
| C | 文書が四経路を正として名指し、P0-3 の完了条件が「plugin 契約に入る範囲＋別軸の文書化」へ書き換えられている |

## 4. 本稿が決めていないこと

- A/B/C のどれを採るか。
- Operator/Language の選択を plugin Catalog へ写す具体的な橋渡しの設計。
- Lock の形式版を上げるかどうか。
- 「横断 Plugin」（`editor-intelligence` が `role-partial`）を A/B/C のどこに位置づけるか。

**私はこの三択を決めていない。** role 表の note に機構名を足したのは、状態語だけが「未対応」と読まれるのを防ぐためであり、契約の採用ではない（`status` と `capabilityKinds` は変更していない）。

## 5. この判断材料が依拠した実測

- `plugin-inventory -workspace reference/workspace -environment development` の `roles[]`・`levels[]`・`totals`
- `plugin-resolve` の結果キーが `environment`・`plugins`・`capabilities` の3つで `notEstablished` を持たないこと
- `plugin-dependency-closure` / `plugin-dependency-coupling` の `-plugin`（宣言済みプラグイン）経路
- `plugin-runtime-plan` が計画までで実呼出しをしないこと
- `cmd/tei` の実画面描画試験が pristine main でも赤いこと（本件と無関係）

詳細と証拠ファイルは[実測記録](../evidence/PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14/README.md)にある。
