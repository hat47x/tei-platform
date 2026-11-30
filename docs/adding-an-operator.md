# 出荷する Operator 実装を一つ足す

演算子の宣言から、実PostgreSQLの行で判定されCIに登録されるまでを、**一続きの手順**として示します。設計判断の記録は[規則の正規形とOperator署名](../plan/design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md)、用語は[命名規則](naming.md)にあります。

**状態の言葉**は[いま進めること](../plan/NOW.md)の決まりに従います。「動く」は実際のDBか画面で確かめたものだけ、「試験だけ」は合成の入力や代役で確かめたものです。実DBの試験が無い operator は「試験だけ」と書き、「動く」と呼びません。

## 1. 署名を設計文書で決める

[規則の正規形とOperator署名](../plan/design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md) の **§3**（Operatorの署名）に従い、入力を宣言します。型ごとの表記法は **§8.3**、実装へ値を渡す形は **§8.4〜§8.7** を参照してください。

```tei
operator sales.within:
  takes value: number
  takes low: number
  takes high: number
```

- 入力の**名前と型**（`number`／`date`／`text`／`truth`／`any`／`presence`）を署名に書きます。第1入力は規則の主語が一度だけ読み、残りは規則が名前で割り当てます。
- 読み替え（`absent as <名前>`）を使う場合は **§8.7**、行集合の形（`of each row`）は **§8.1**・**§8.6**、空の関係は **§8.2** を確認してください。

## 2. `NamedImplementation` を登録する

[`internal/semantic/validationeval/operator_selection.go`](../internal/semantic/validationeval/operator_selection.go) の `BuiltinImplementations()`（`:93` 付近）に、**ID・Input・実装関数**を持つ一つを追加します。利用できる欄は型ごとに決まっています（`Number`・`Numbers`・`NumberRows`・`Values`・`ValueRows`・`Presence`・`PresenceRows`・`Absent`・`AbsentValue`）。既存の `tei.number.within`・`tei.number.every-within` などの登録を型として確認し、**同じ演算子IDを二重に登録しない**こと。

解決自体は `ResolveImplementations`（`:845` 付近）が行います。ここは編集しないでください。実装を選ばないWorkspaceは `no selected implementation` で止まり、それが唯一の正しい振る舞いです。

## 3. 例の表を `*.tei.md` に置く

設計文書 **§8.1**（`:214` 付近）の記法で、署名の入力名を列にした表を宣言の近くに書きます。行集合では `cases of <operator> expecting <answer>` を使い、列は署名の入力名だけにします（設計文書 `:230` 付近の例）。

```markdown
<!-- tei: cases of sales.within expecting satisfied -->
| value | low | high |
| --- | --- | --- |
| 5 | 0 | 10 |
```

- 例は**実装と独立に**手で決めます。実装を動かした後に出力を期待にコピーしないこと（[作業ガイド §3](agent-development-guide.md#3-実装と設計の原則)）。
- 適合する実装を選ぶWorkspaceでは `tei validate` が例と実装を照合します。期待だけを変えた表は `TEI_OPERATOR_IMPLEMENTATION_MISMATCH` で拒否されます。

## 4. 試験を書く

| 層 | 場所 | 例 |
| --- | --- | --- |
| 意味・変換・診断 | `internal/syntax`・`internal/validation`・`internal/workspace` | `internal/validation/operator_absent_mapping_type_test.go` |
| 評価（合成） | `internal/semantic/validationeval` | `operator_selection_test.go` など |
| 実DBの行 | `cmd/tei/*_real_db_test.go` | `cmd/tei/one_record_number_real_db_test.go` |

実DBの試験は、`one_record_number_real_db_test.go` の型を踏襲します。この型が**使い捨てDBの確認**を担うため、省略できません。

```go
const databaseName = "tei_destination_order_e2e"
dsn := os.Getenv("TEI_VIEW_PG_DSN")
if dsn == "" { t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL not run") }
if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
    t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", databaseName)
}
// current_database() が databaseName と一致することを確かめてから Seed を流す
```

Seed は `testdata/destination-order-change/seed.sql` を読み、期待は**Seedの既知の行と契約から手で決めます**（`low <= value <= high` など）。実行結果は読み返しません。

## 5. CI に登録する

[`.github/workflows/tei-postgres-unrun-suites-ci.yml`](../.github/workflows/tei-postgres-unrun-suites-ci.yml) の**4か所**を更新します。登録しないと、実DBで確かめたことにならず、他の変更が壊しても気づけません。

| # | 箇所 | 何をするか |
| --- | --- | --- |
| 1 | `paths:`（`:11`・`:88` 付近、pull_request と push の両方） | 追加・変更したテストファイルのパスを書く。同じファイルが両方に必要 |
| 2 | 整形（`:245`・`:268` 付近） | 追加したテストファイルを `gofmt -d` の対象へ入れる |
| 3 | 実行（`:297` 付近） | `go test -run '^TestXxx$'` の名前を、該当する `go test` 行へ足す |
| 4 | `required=`（`:391` 付近） | **テスト名を一つずつ**書く。名前で縛ることで、テストが renamed / 消えても「何も走らず緑」になりません |

環境変数（`:190` 付近）は**新しく増やさない**でください。DB名は「the names here are part of the contract」（`:195` 付近）とコメントされている契約です。同じDBを使う試験は同じDSNを使い、分離確認変数（`TEI_VIEW_PG_CONFIRM_ISOLATED` 等）を設定します。

## 6. 状態の言葉を更新する

実DBの試験がCIの必須PASSに入ったら、[`plan/NOW.md`](../plan/NOW.md) の該当する道の記述を「試験だけ」から**「動く（実DB）」**へ改め、PR番号と確かめた内容（どの受注・どの行・どんな答え）を一文で書きます。次の製品変更も、この文書で名指し直します。

## 確認すること

- [ ] 同じ演算子IDが既に登録されていない（`BuiltinImplementations` を確認）
- [ ] 新しい診断コードを足したなら、それを発生させる試験がある（[CONTRIBUTING](../CONTRIBUTING.md)）
- [ ] 例の表は手で決め、実行結果からコピリしていない
- [ ] CI の `paths:`・整形・実行・`required=` の4か所を更新した
- [ ] `go test ./tools/repository-plan-check` と `python -B tools/check-public-boundary/check.py --root .` を通した
