# 宣言的機構の本番接続の棚卸し 2026-12-08

- Status: **実測。** 宣言的機構を持つパッケージを対象に、本番経路からの到達性と呼出し元を数えた。
- 対象: `internal/hook`・`internal/execution`・`internal/decisiontable`・`internal/directexecution`・`internal/effectlog`・`internal/executionobservation`・`internal/validation`

## 1. なぜこれを測るか

TEI は「宣言を書けば機構が動く」形を採る。**だが機構が実装されていても本番経路に接続されていなければ、宣言は何も動かさない。** この差は、コードを読むだけでは見えない——関数が在ることは、その関数が呼ばれることを意味しない。

既に個別には記録されている（`HOOK_OUTCOME_AND_STEP_SKIP_DECLARATION_BOUNDARY_2026-12.md` が `execution.RulePreconditions` の本番呼出し元0件を、`RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md` が `RunSequence` の未接続を書いている）。**本稿はそれを体系にし、未記録のものを名指す。**

## 2. 数え方（誤りやすい点）

**名前だけで検索すると、散文と文字列リテラルを拾う。** 実測: `execution.Compensate` の名前は生産コードに2件当たるが、どちらも呼出しではない——`internal/failure/failure.go` の doc コメント中の語と、`internal/validation/effectrule.go` の文字列リテラル `"compensate"`（効果規則の種類名）。

**正しい数え方:** (1) `パッケージ名.関数名(` の形で修飾呼出しを探す、(2) 同一パッケージ内の非修飾呼出しも数える（パッケージの入口が兄弟ファイルから呼ばれるのは正常な接続）、(3) **当たった行を読み、宣言行・コメント・文字列リテラルを除く**。

**一度目の測定は (2) を落としていた。** 同一パッケージ内の呼出しを除外したため、`validation` の27関数が軒並み「呼出し元0件」と出た——**家族内の呼出しを除くと、正常に接続された入口が未接続に見える。**

## 3. パッケージの到達性

本番コード（`internal/` と `cmd/` の `_test.go` 以外）が、そのパッケージの識別子を参照するかで判定した。

| パッケージ | 本番からの到達 | 参照するファイル数 |
| --- | --- | --- |
| `internal/validation` | **到達する** | 31 |
| `internal/hook` | **到達する** | 13 |
| `internal/execution` | **到達する** | 9 |
| `internal/decisiontable` | **到達する** | 5 |
| `internal/effectlog` | **到達する** | 4 |
| `internal/executionobservation` | **到達する** | 1 |
| **`internal/directexecution`** | **到達しない** | **0** |

## 4. 新しく分かったこと（未記録だったもの）

### 4.1 `internal/directexecution` は本番から到達しない

**パッケージ全体が本番経路から参照されていない。** 宣言は `PackageSchema = "tei.direct-execution/v0"`、入口は `Run(opts Options) (Evidence, error)`（`internal/directexecution/direct.go:17`）。参照は同パッケージの試験のみ。

**`plan/design` と `docs` の公開文書に `directexecution` の言及は0件である。** つまり**この機構は、実装と試験だけを持ち、本番の経路と説明を持たない。**

### 4.2 `internal/workspace/decision_inference.go` は共有実装を「委譲せず複製」しており、複製側が dead

同じディレクトリの `decision_order.go` は**正しく委譲している**——`workspace.ApplyOrderedDecision` が `decisiontable.ApplyOrderedDecision` を呼び、型を変換して返す（`decision_order.go:139`・`:145`）。型の橋渡しは `DecisionTable.AsDecisionTable()`（`decision_table.go:481`）。

**だが `decision_inference.go` は委譲せず、`internal/decisiontable/inference.go` の実装をそのまま複製している。** その複製のうち次が **dead**（本番から一度も参照されない）:

| シンボル | 状態 | 根拠 |
| --- | --- | --- |
| `ApplyDecisionTable`（単数形） | **dead** | `workspace.ApplyDecisionTable(` の本番呼出し **0件**。同一パッケージ内の他ファイルからの参照も無い（`decision_order.go:10` の**コメント**に名前が出るだけ） |
| `ApplyDecisionTableToRecords`（一括形） | **dead** | `ApplyDecisionTableToRecords` の本番呼出しは **0件**（`decisiontable` 側の同名定義にも呼出し元が無い） |
| `DecisionBatchRecord`（型） | **dead** | 参照0件 |

**このファイルの他の9シンボル（型と、`decision_order.go` が橋渡しに使う型）は生きている。** したがって**ファイルごと消すのではなく、dead な3つを名指しで除く形になる**——が、どれを正本として残すかは設計判断である。

### 4.3 複製された一括形は、共有実装と**振る舞いが違う**

`ApplyDecisionTableToRecords` の二つの実装は、同じ名前・同じシグネチャで**受理する hit policy が違う**。

| 実装 | 受理する hit policy |
| --- | --- |
| `internal/decisiontable/inference.go:333` | **`DecisionHitPolicyUnique` と `DecisionHitPolicyFirst` の二つ** |
| `internal/workspace/decision_inference.go:334` | **`syntax.DecisionHitPolicyUnique` のみ**（`first` を拒む） |

**今は両方 dead なので、この差は表に出ていない。** だが**どちらか一方を将来接続した人が、もう一方の期待と違う結果を得る。** **dead な複製は、それ自体が欠陥ではないが、接続した瞬間に欠陥になる。**

## 5. 既に記録されていたこと（本稿の新発見ではない）

`internal/execution` には**本番呼出し元0件の exported 関数が7つ**ある——`Compensate`・`EffectsOutsideTransaction`・`GuardFromGrants`・`PermissionPreconditions`・`RequirementsFromCatalog`・`RulePreconditions`・`RunStep`。**このうち `RulePreconditions` の0件は既に上記の設計文書に記録されている。** 他の6つは本稿で初めて名指すが、**「効果の外部呼出しが未実装である」ことは `plan/NOW.md` に記録済み**であり、`Compensate`・`EffectsOutsideTransaction` はその範囲にある。

## 6. この文書が主張しないこと

- **「dead な関数は消すべき」とは書かない。** 残す・除く・接続するのいずれも設計判断であり、本稿は状態を測って名指すまでである。
- **`internal/directexecution` が不要だとは書かない。** 本番未到達と文書0件という**事実**だけを書く。意図的に試験専用として置かれた可能性を排除しない。
- **7つの `execution` 関数すべてが未接続だと一般化しない。** 数えたのは**本番の呼出し元が0件**という事実であり、**将来接続する予定の有無は測っていない**。
- **この棚卸しは対象パッケージを7つに限った。** `internal` の全パッケージを対象にしたとは書かない。
