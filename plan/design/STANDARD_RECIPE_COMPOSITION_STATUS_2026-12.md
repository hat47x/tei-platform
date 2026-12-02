# 標準Recipeの構成状態：少量の宣言から、どこまで機能になるかを読む

- 状態: **実装済みの読み取り専用投影**。`tei recipes` と `internal/operations` の `DeriveStandardRecipes` が現行mainに入る版の設計記録である。実行・権限・画面生成・Recipeの上書き規則は**この文書では決めない**。
- 関連: [#1127](https://github.com/hat47x/tei-platform/issues/1127)（Data-firstから標準CRUDまで）、[#3796](https://github.com/hat47x/tei-platform/issues/3796)（標準構成の製品受入）、[#5862](https://github.com/hat47x/tei-platform/issues/5862)（Recipe更新で案件の明示設定を失わない）、[#5931](https://github.com/hat47x/tei-platform/issues/5931)（P番号からRecipeへ到達する手段）
- 前提: [標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)、[操作面の導出](OPERATION_SURFACE_DESIGN_2026-11.md)（特に §14 W3 と「追記（2026-11-07）」）、[Application Pattern v1](APPLICATION_PATTERN_V1_DESIGN.md)、[モデル駆動パターンの保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)
- 参照実装: [操作とPatternの突き合わせ](../../plan/evidence/OPERATION_PATTERN_CROSSWALK_REFERENCE_2026-11-07/README.md)（W3の対応表を試した記録）

## 1. 解く問い

TEIの標準化の目的は、**少量の宣言から実用的な機能を構築できること**である。ところが現行の読み取り専用コマンドは、問いが細かく分かれていた。

| 既存のコマンド | 答える問い | 答えない問い |
| --- | --- | --- |
| `tei operations` | どの標準操作が導出されたか | そのDataは機能としてどこまで使えるか、次に何を宣言すれば増えるか |
| `tei operation-contract` | 操作**一つ**の型付き契約 | 複数Dataの構成状態、宣言との対応 |
| `tei operation-form` | 操作**一つ**の画面材料 | 同上 |
| `tei view` / `tei inspect` | 意味・投影の全体 | 導出との突き合わせ |

設計者は、宣言を一つ足すたびに複数コマンドの出力を頭の中で突き合わせる必要があった。`tei recipes` はその突き合わせを**一つの投影**にまとめ、**「どこまで機能になっていて、次に何を宣言すれば一つ増えるか」**をData単位で返す。

## 2. 何を返すか

一つの応答は、Applicationごと・Dataごとに次の一組を返す。

| 欄 | 内容 |
| --- | --- |
| `operations` / `operationIds` | そのDataに既に導出されている操作種別とID（操作面の部分集合） |
| `declarations` | そのDataを名指している宣言済みPattern（`pattern`・`kind`・`via`・`subject`） |
| `gaps` | 操作面が返した未解決をそのまま。語彙を増やさない |
| `state` | `usable`（`list`と`read`が揃う）・`partial`（一部のみ）・`blocked`（導出ゼロ） |
| `nextStep` | 未解決のうち操作種別の順序で最初の一つ。無ければ**付かない** |
| `basis` | どのaliasとpersistence mappingから導出したか |

`via` は宣言がDataをどう名指したかを示す。`data`（`browse`・`record`）、`relation`（`reference`・`header-detail`はRelationのtarget Data）、`capability`（`command`はCapabilityの効果の対象Data）。

## 3. 何を導出し、何を導出しないか

### 3.1 操作は再導出しない

`operations` は既存の `DeriveOperationSurface` の出力をDataで束ね直したものだけである。二つ目の導出規則を作らない。したがって、操作面の規則が変われば `tei recipes` も同じだけ変わる。

### 3.2 宣言は「並べる」だけで、置き換えない

W3（宣言と導出の優先順位）は[操作面の設計](OPERATION_SURFACE_DESIGN_2026-11.md)で**未決**のままである。本投影は、宣言されたPatternを導出の**隣に**並べるだけで、`origin` を `declared` に変えたり、導出操作を抑制（`overriddenBy`）したりしない。`authorityLimits` に `declared-pattern-is-reported-beside-the-derivation-not-instead-of-it` を必ず含め、この境界を応答自身に書く。

### 3.3 効果を持たない `command` はDataを名指さない

Capabilityが `effect` を宣言していない `command` は、この投影ではどのDataにも付かない。既定値で埋めない。参照Workspaceの `order_entry.submit_order` はこの形で、`declarations` に現れない（参照実装の[観測](../../plan/evidence/OPERATION_PATTERN_CROSSWALK_REFERENCE_2026-11-07/README.md)と同じ読み）。

### 3.4 `nextStep` は助言を発明しない

`nextStep` は `gaps` の要素の一つを選ぶだけで、新しい理由を書かない。順序は操作種別（`list` < `read` < `create` < `update` < `retire`）、次に種別名と理由で決まる。未解決が無ければ `nextStep` は**付かない**。空の助言で「次はこれ」と言わない。

### 3.5 状態は実行可否ではない

`usable` は「`list` と `read` が導出された」以上の意味を持たない。Providerの存在、権限、効果、画面生成、同時更新の保証は別の資格である。`authorityLimits` の `composition-status-is-not-execution-authority` がその境界を明示する。

## 4. 独立Expected

`internal/operations/recipe_test.go` は合成fixture（4 Data: フル導出・keyless・read-only alias・relation経由）に対して、**fixtureの宣言から手で書いた**期待と応答を照合する。`cmd/tei/cli_recipes_test.go` は実CLIを起動し、参照Workspace（`reference/workspace`、`reference/model-driven-pattern/workspace`）の宣言から手で書いた期待と、封筒・`application`フィルタ・引数失敗の振る舞いを照合する。実装出力から期待を逆算しない。

| 期待 | 何を固定するか |
| --- | --- |
| Dataごとの操作種別 | 操作面の部分集合であること、順序が安定すること |
| `state` | `list`+`read` の有無だけで決まること（`sales.note` は `partial`） |
| `nextStep` | 報告順ではなく操作種別順で選ばれること、`gaps` の要素と同一であること |
| `declarations` | `data`/`relation`/`capability` の三経路と `subject`、効果なし `command` が付かないこと |
| 決定性 | 同じWorldから二回導出して同一になること |
| フィルタ | 絞るだけで広げないこと、未知のApplicationで空になること |

## 5. 実行方法

```sh
go run ./cmd/tei recipes -workspace reference/workspace -application order_entry
go run ./cmd/tei recipes -workspace reference/model-driven-pattern/workspace
go test ./internal/operations -run StandardRecipes -count=1
go test ./cmd/tei -run TestRecipesCommand -count=1
```

引数誤りは他の読み取り専用コマンドと同じく、stdoutに一つの `INVALID_ARGUMENT` 封筒・終了コード2で答える。

## 6. 今回の確定範囲と、次に決めること

**確定したこと**は、少量の宣言から**どこまで機能になっているか**と**次に何を宣言すれば一つ増えるか**を、既存の導出と宣言から一つの読み取り専用投影として返せること、そしてその読みが独立Expectedで固定されていることである。新しいDSL構文、Recipeの保存形式、第二の導出規則は追加していない。

**決めていないこと**（既存の担当へ返す）:

- W3の上書き規則（宣言が導出を置き換えるか）は未決のまま。本投影はそれを前提にしない。
- Recipeを**適用**する操作（追加・既定値・案件差分・更新・解除）は[#5862](https://github.com/hat47x/tei-platform/issues/5862)の担当で、本投影は適用しない。
- P番号から配布パック・Recipeへ到達する目録は[#5931](https://github.com/hat47x/tei-platform/issues/5931)の担当。本投影はWorkspace内の宣言だけを読む。
- 画面生成・実Provider・実DB・Owner意味受理は、[モデル駆動パターンの保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)のU8・U1〜U12のまま。
- 標準Recipeの**製品受入**（中小規模案件の達成率）は[#3796](https://github.com/hat47x/tei-platform/issues/3796)の担当。本投影はその測定の入力を一つ増やすが、達成率を主張しない。
