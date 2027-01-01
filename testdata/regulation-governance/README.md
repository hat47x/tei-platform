# 規程ガバナンスの実PostgreSQL受入Fixture

`examples/regulation-governance` の意味モデルを、実PostgreSQLの行に対して読む試験の入力である。DDLはWorkspaceの宣言から `tei desired-schema` で生成し、このディレクトリはSeedだけを持つ。期待は試験側にSeedから独立に書いている（CLIの出力を写していない）。

## Seedの内容

規程2件（`REG-SALES-01`、`REG-OPS-02`）と条項3件、方針3件、統制3件、例外15件を入れる。例外は次の境界を一行ずつ持つ。

| 例外 | 何を確かめるか |
| --- | --- |
| `EXC-ACTIVE` | 承認済み・期間内・範囲一致。例外が義務を覆う |
| `EXC-EXPIRED` | 承認はあるが期間外。期限切れは覆わない |
| `EXC-SOD` | 申請者と承認者が同じ。職務分掌違反は覆わない |
| `EXC-REVOKED` | 失効日が評価時点より前。失効は覆わない |
| `EXC-SCOPE` | 範囲が `warehouse.pick`。範囲不一致は覆わない |
| `EXC-UNBOUNDED` | 終了日が無い。期間を読めないので判定できない（`undecided`） |
| `EXC-ROLE` | 承認roleが統制のroleと違う。覆わない |
| `EXC-FUTURE` | 評価時点より後に承認・開始。覆わない |
| `EXC-NO-APPROVAL` | 承認日が無い。承認の形の規則が不成立 |
| `EXC-NO-APPROVER` | 承認者が無い。承認の形の規則が不成立 |
| `EXC-REVERSED` | 開始が終了より後。期間の規則が不成立 |
| `EXC-LATE` | 承認日が開始より後。承認順序の規則が不成立 |
| `EXC-REVOKE-EARLY` | 失効が承認より前。失効順序の規則が不成立 |
| `EXC-OPS` | 別の規程（`REG-OPS-02`）。この規程の読みには出ない |
| `EXC-RETAIN` | 対象種別が `data`。適用範囲の決定が `not-applies` を返す |

## 事実を誰が用意するか

承認と期間の事実（`exception_granted`・`exception_in_period`）は、決定表の `derives` が名指す規則が、読んだ行の値から導く。SQLは日付・申請者・承認者・承認role・統制の要求role・評価時点を返すだけで、この2つを計算しない。

残る4つの真偽値（`exception_scope_matches`・`subject_kind_matches`・`org_unit_matches`・`regulation_in_period`）は、`databases/governance-core/query-realizations/exception-find-by-regulation.sql` が評価時点・対象・組織の入力から導く。保存列ではなく、決定表はその結果だけを読む。読めない事実はNULLとして返し、決定表は `undecided` を返す（falseに丸めない）。

## 実行

使い捨ての空DB（名前 `tei_regulation_governance_e2e`）を用意し、次を設定する。

```bash
export TEI_VIEW_PG_DSN='postgres://<利用者>@localhost:5432/tei_regulation_governance_e2e?sslmode=disable'
export TEI_VIEW_PG_CONFIRM_ISOLATED=tei_regulation_governance_e2e
go test ./cmd/tei -run '^TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI$' -count=1 -v
```

DSN未設定のときはSKIPする。**SKIPは成功ではない。** CIの `tei-regulation-governance-postgres-ci.yml` はDSNを設定して実行し、SKIPを拒否する。

## 確かめないこと

- 実承認権限・実署名・実Host認可（別Issue #8018）。
- 実Consumerの到達性。
- 文字を読む判定表 `governance.change_reverify` の答える範囲（`DECISION_UNPROVED` 1件のまま）。
