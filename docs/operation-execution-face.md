# 操作契約の実行面を読み、確かめる

この文書は、`tei operation-contract`・`tei run-plan` が返す**実行面**（`execution` と `delegation`）を、人間が読み解き、確かめるための案内です。契約そのものの仕様や設計判断をここで新たに定義しません。正本は [実行計画の設計](../plan/design/RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md) と実装、検証は各試験です。

## 1. 二つの読み口

| 読み口 | 何を答えるか | 主な出所 |
| --- | --- | --- |
| `tei operation-contract` の `execution` | その**操作**が計画の中でどう扱われるか（計画所属・順序・依存・再開・同時実行・自律・作用・retry・receipt・delegation・class） | `internal/operations/operation_execution.go` |
| `tei run-plan` の `preflight` | その**計画の今回の実行**が何をするか（段ごとの状態・止まる位置・委譲可否・記録の有無・同時実行の競合） | `internal/execution/preflight.go`、`cmd/tei/cli_run_plan.go` |

両者は同じ宣言から同じ関数で導出されるため、同じ事実について食い違えません。それを固定しているのが `cmd/tei/cli_execution_surface_agreement_test.go` です。

## 2. 欄と、それを実行している機構

| 欄 | 宣言 | 実際に決める場所 |
| --- | --- | --- |
| 計画所属・順序・依存 | `run-plan` の `operation` の並び | `internal/operations` の投影。実行順は `internal/execution/runplan.go` の段ループ |
| 再開 | `resume checkpoint` | `internal/runlog.DecideFor`（記録の最新状態と版の一致で決める） |
| 同時実行 | `concurrency singleton` | `internal/execution/concurrency.go`。`runlog.File` の全記録を読み、同じ計画の未完了 run を競合とする |
| 自律区分 | `autonomy unattended` | `internal/execution/runplan.go` の `dispositionFor`（前提未達で段の手前で止まる） |
| 作用 | capability の `effect` | `internal/command` の境界（`externalEffect` は常に unknown） |
| retry | 宣言なし | **失敗の級**は境界（`failure.RetryPolicy`）、**試行回数**は未宣言で Host の責務 |
| receipt | capability の `receipt required` | `internal/execution/lifecycle_receipt.go`（生涯記録へ試行ごとに書く）と run journal |
| delegation | pattern の `bind http-api` | `internal/operations` の `httpBindingForCapability`（`operation-api` と同じ宣言を読む） |
| class | 作用・binding の宣言 | `internal/operations` の `executionClassFor`（純粋計算・業務作用・外部呼出し） |

宣言が**無い**場合の振る舞いも契約に書いてあります（`resumeReason`・`concurrencyReason`・`autonomyReason`）。空欄は「未計算」ではなく、その場合の実行上の意味を持つためです（`internal/operations/plan_strategy.go`）。

## 3. この面が**証明しない**こと

実行面を読むときに、読み過ぎないための一線です。いずれも性格づけ試験で固定されています。

| 読み過ぎ | 実際 | 固定している試験 |
| --- | --- | --- |
| receipt がある = Provider が効果を適用した | receipt は**境界が答えたこと**の記録。段関数の `resolved` も効果の受領ではない | `internal/execution/org_case_runplan_receipt_boundary_test.go` |
| `receipt required` を満たせない実行を止める = 認可の確認 | 止めるのは**宣言の不足**だけ。Host の Grant 確認ではない | 同上 |
| `eligible: true` = 委譲してよい | **材料**であり決定ではない。行き先を名指さない | 同上 |
| `lookup-observed` = 業務が完了した | 届いた答えであって業務結果ではない（U15 未決） | `cmd/tei/cli_run_plan_external_lookup.go` と #8996 の試験 |
| `singleton` = 排他ロック | 単一 journal に見える別の未完了 run を開始前に検査する。**同じ journal でも検査と追記は原子的ではない**。必要な排他は既存 Host・DB・スケジューラが担う | `internal/execution/org_case_singleton_boundary_test.go`、[#9028 の同一 journal の反例](https://github.com/hat47x/tei-platform/issues/9028#issuecomment-7776507026) |
| 「直前の試行」を照会すればよい | **実際に送出した試行**を問う。照会だけの試行を問うと、送出済みの仕事を未作用と読む | `internal/execution/resolve_receipts_test.go` |
| 「検査できない」 = 「空いている」 | 誤り。runner は拒否し、preflight は未検査と述べる | 同上・`cmd/tei/cli_run_plan_singleton_test.go` |

さらに、EKI の結果照会は外部呼出しの照会語彙に対応しません（受理で Task ID ができた後は「何も送っていない」が起こらないため）。[参照ジョブ実行の README](../tools/reference-job-workflow/README.md#結果照会の語彙は外部呼出しの照会語彙と対応しない2026-12-16) に理由と試験を記しています。

## 4. 確かめ方

```sh
# 契約の実行面（1操作）
go run ./cmd/tei operation-contract -workspace examples/remote-supply -application remote_supply -operation remote_supply.create.supply.inquiry

# 計画の答え（段ごとの状態・委譲可否・記録の有無）
go run ./cmd/tei run-plan -workspace examples/etl-first-slice/workspace -run-plan etl.first_slice.batch -input order_id=1001

# 二つの読み口が同じ事実を答えること
go test ./cmd/tei -run '^TestTheContractAndThePlanAnswerTheSameExecutionFacts$' -count=1

# 実行面の約束をREADMEの例で確かめる
go run ./tools/readme-bdd -readme examples/remote-supply/README.md
go run ./tools/readme-bdd -readme examples/etl-first-slice/README.md

# 何を証明しないかの性格づけ
go test ./internal/execution -run '^TestOrgCaseRunPlan' -count=1
```

README の例（[README駆動BDD](readme-driven-bdd.md)）は、期待を宣言から書いた独立Expectedです。実装の出力を写していません。

### 実DBを更新・削除するときは、読んだ値も渡す

版を宣言していないデータの更新は、変える項目ごとに、読んだときの値を必要とします。欠けていれば `INVALID_COMMAND_INPUT` で断り、その更新は何も書きません。`tei view` はこのコードで失敗しますが、`tei run-plan` はコマンド自体は `ok: true`・終了コード0で終わり、その段の `run.steps[].status` が `rejected` になり、`detail` がこのコードで始まります。事前確認は、読んだ値が足りないことを知らせません。版を宣言したデータの更新と削除は、読んだ版を必要とします。`<属性>` は、複数の段を持つ計画では完全なID（`sales.order.status` など）で書きます。

| 状況 | `tei view … -execute -postgres-store` | `tei run-plan … -execute -store-dsn` |
| --- | --- | --- |
| 読んだ値があった | `-input expected:<属性>=<読んだ値>` | `-operation-input expected:<属性>=<読んだ値>` |
| 値がなかった（NULL） | `-input expected_null:<属性>=` | `-operation-input expected_null:<属性>=` |
| 版を宣言したデータ | `-input expected_version=<読んだ版>` | `-operation-input expected_version=<読んだ版>` |

`tei view … -command` の `-input` に書ける名前は、その能力の宣言入力、上の表の読んだ値、そのパターンのフックが読む属性の名前です。ほかの名前は、計画だけの呼出しでも実行でも、終了1の `INVALID_COMMAND_INPUT` で断り、何も書きません。この入口が見るのは名前だけです。読んだ値の予約名は形だけで受け、その属性や版が保存先と照合できるかは実DBの更新・削除が確かめます（計画だけの呼出しと参照実行は確かめません）。フックの読む属性も、宣言にあれば受けます。そのフックが今回の実行で走ったかは、応答の `hooks` で確かめます。

読んだ値なしで動いていた呼出しと実行計画は、直す必要があります。複数の段を持つ計画の扱いと限界は[標準CRUDの導出](../plan/design/DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)の N-1127-03 に置きます。

## 5. 未決と未実施

| 項目 | 状態 |
| --- | --- |
| `concurrency` の省略・`per-key` と排他 | 省略と `per-key` は横断検査なし。`singleton` も開始前検査に限る。[#9028 の委任判断](https://github.com/hat47x/tei-platform/issues/9028#issuecomment-7802124464)を参照。実 Host・DB を使った排他の検証はこの文書の範囲外 |
| 実DBへの `-store-dsn` 実行 | 1段の更新は実PostgreSQLの試験がある（`cmd/tei/cli_view_transition_refusal_pg_test.go`）。receipt の実DB観測は未確認 |
| EKI への実委譲・EKI 結果経路との統一、業務回答本文の扱い | 未決（U13・U15）。[#8826](https://github.com/hat47x/tei-platform/issues/8826)・[#4194](https://github.com/hat47x/tei-platform/issues/4194) |
| `detailGuard digest` を満たす経路 | run-plan は宣言を名指して拒否する（正しい状態）。明細の一括保存と、参照Hostの宣言更新は、確定の取引の中で照合する（[保存機構のREADME](../internal/saveunit/README.md#明細の集合の照合detailguard-digest)）。run-planの充足経路は [#8359](https://github.com/hat47x/tei-platform/issues/8359)・[#8095](https://github.com/hat47x/tei-platform/issues/8095) の進展待ち |
| `resources`・`dueTime` | 宣言が無く、Host・Provider の責務。既定値を捏造しない |

## 6. この文書自身の限界

- 実行面の**意味の受理**（その意味でよいという Owner の判断）を示しません。
- 記載した試験の実行結果を、この文書は保証しません。実行は CI と上記コマンドの責務です。
- 図や経路の全体像は [全体構成](architecture.md) と [実行計画の設計](../plan/design/RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md) を参照してください。
