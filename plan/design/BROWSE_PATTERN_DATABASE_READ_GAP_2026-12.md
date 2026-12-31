# 一覧（browse Pattern）を実DBから読む経路

- 状態: **実装済みの現行基線**（2026年12月4日に実DBで実測。下の「現在の結論」を参照）

## 役割

この文書は、**`browse` Pattern を実PostgreSQLから読む経路**が、製品CLI・参照Consumer・第一Web Target のどこで成立するかを一箇所に整理する。**もとは「不足の記録」として書いた**（2026年12月2日、当時は製品CLIに経路が無かった）。**その不足は #6817 で解消した**ので、**今は「何が動き、何が動かないか」の記録**として残す。

## 正本との関係

- **作業の進行状況と完了条件は GitHub Issue を正本とする**（本節が扱うのは#2586・#1119の周辺）。
- **採用した設計判断は ADR を正本とする**（`browse` の所有境界は [ADR-0017](../adr/0017-application-pattern-ownership.md)、authoring source は [ADR-0018](../adr/0018-application-pattern-authoring-source.md)）。
- **現行実装の構成は [`docs/architecture.md`](../../docs/architecture.md) を正本とする。** 本文書はその説明を複製しない。
- **実装状況は [`docs/status.md`](../../docs/status.md) を正本とする。**

## 対象範囲

扱う: `browse` Pattern の**実DB読み取り**が、製品CLI・参照Consumer・第一Web Target のどこで成立するか。

扱わない: `browse` の意味論（ADR-0017/0018 の範囲）、画面の見た目、他 Pattern 種別の実DB読み取り。

## 現在の結論（2026年12月4日に実測）

**`tei view -environment` は `browse` Pattern を実PostgreSQLから読む**（[#6817](https://github.com/hat47x/tei-platform/pull/6817)）。

```text
$ TEI_VIEW_PG_DSN=<隔離DB> TEI_VIEW_PG_CONFIRM_ISOLATED=<DB名> \
  go test -run '^TestBrowsePatternReadsRealPostgresThroughTheProductCLI$' ./cmd/tei
--- PASS: TestBrowsePatternReadsRealPostgresThroughTheProductCLI (29.85s)
    --- PASS: …/the_list_is_the_rows_the_Query_selected
    --- PASS: …/coverage_stays_partial_and_says_why
    --- PASS: …/rules_about_other_Data_are_reported_not_asked
    --- PASS: …/the_page_states_the_coverage
    --- PASS: …/undeclared_and_missing_inputs_are_refused
```

**私は 2026年12月4日に、ローカルの隔離DB（`tei_browse_read_e2e`、PostgreSQL 17.12）でこの試験を自分で走らせて PASS を確認した。**

### 何を返すか（`cmd/tei/cli_view_browse.go`）

`--environment` 付きの `tei view` は、**Pattern の種類を先に解決**し（`applicationview.PatternKind`）、`browse` なら**別の型 `browseRead`** で答える。`destinationRead`（header-detail 用）を**流用しない**——理由は型のコメントに書かれている。

| 返すもの | 内容 |
| --- | --- |
| `coverage` | **常に `partial`**。browse の Query は WHERE・LIMIT・ORDER BY を持ち得るので、関係の全件を読んだとは言えない。**`coverageWhy` が理由を述べる**。これは読めたときの値である。`VIEW_EXECUTION_FAILED` で終わったときは、応答の最上位が `unestablished` になる（[CLIの出力契約](CLI_JSON_OUTPUT_CONTRACT_2026-10.md)の `view`） |
| `rows` | **Query が選んだ行**（関係の全件ではない） |
| `perRow` | **行に属する規則だけ**を答える |
| `notAsked` | **他の Data についての規則**を、答えずに理由付きで並べる（ページの行で答えると、関係について答えたように読まれるため） |

**この「常に partial」「他の Data の規則は答えない」は、header-detail の読みと混ぜないための境界である。** 種類を解決してから分岐するので、**失敗から種類を推測することはない**。

**`notAsked` の範囲（実装を読んで確かめた。2026年12月5日）。** 対象は **`Application` が使う規則の集合**（`resolver.ResolveApplicationValidations(appID)` が返すもの）であり、**Workspace のすべての規則ではない。** そのうち、次のどちらかに当たる規則だけが `notAsked` に入る——(1) **規則が名指す属性が、読んだ行の Data の属性でない**（他の Data についての規則）、(2) **規則が名指す関係が、この Pattern が読む関係と違う**（`rule.Relation != relation.ID`）。**「関係の全行について」の規則はこれとは別に `notAsked` へ入る**（`detail.Decide` が `decisions.Relation` を返す場合。理由は「ページの行では関係全体を答えられない」）。**それ以外の規則は行ごとに答える**（`perRow`）か、`perRowUndecided` に理由付きで残る。実装は `cmd/tei/cli_view_rule_scope.go` の `ruleNotAskedReason` と `cli_view_browse.go`。

**実DB試験が確かめているのは (1) の1種類だけである**（`browse_read_pg_test.go` の `rules about other Data are reported not asked`）。(2) と「関係の全行」は**実装を読んで判定条件を確認しただけ**で、実DBでは確かめていない。

**(2) は 2026年12月9日に実DBで確かめた。** `cmd/tei/browse_not_asked_relation_real_db_test.go` の `TestABrowseReadDeclinesARuleAboutAnotherRelation` が、Data `sales.order_line` を読む browse Pattern を参照Workspace に**追加**し（既存宣言は触らない）、Application が使う規則 `sales.order.lines.line_number_unique`（Relation は `sales.order.lines`、属性は `sales.order_line.line_number`）を観測する。属性は読んだ行の Data の項目なので (1) は当たらず、規則の関係 `sales.order.lines` は browse 読みが返す関係（Data の id から作った合成関係 `sales.order_line`）と違うので (2) が当たる。実測した出力:

- `notAsked` にその規則が載り、理由は**関係 `sales.order.lines` と、読みが返す関係 `sales.order_line` を名指す**。
- 規則は `perRow` のどの行にも答えていない（関係についての答えと読まれない）。
- 対照的に、属性がこれらの行に属し関係を名指さない2規則（`quantity_positive`・`line_number_positive`）は**全行で回答**される——読みがこの Data に到達していて、すべてを拒否したのではない。

「関係の全行について」の規則は、まだ実DBでは確かめていない。**2026年12月9日の試行で、到達の形が1つ実測で排除された**: Data `sales.order` を読む browse Pattern に、Relation が `sales.order` の relation-unique 規則を足した Workspace は `validate` が通らない。理由は2つ——`UNKNOWN_SEMANTIC_VALIDATION_RELATION`（**`sales.order` は意味モデルの関係として存在しない**。関係の ID は `sales.order.lines` のように親 Data と関係名で決まる）と `HEADER_DETAIL_BINDING_RULE_OTHER_RELATION`（header-detail binding がその関係を読まない規則は、browse が読むかと無関係に受理が止まる）。

**その翌試行で、「Data の id を実在する関係の id と同じにできるか」は構文規則の上で不可能と確定した。** `internal/syntax/parser.go` は Data の id を `namespace + "." + SymbolToSegment(symbol)`（常に2セグメント）で組み、関係の id を `親Dataのid + "." + 関係名`（常に3セグメント以上）で組む。**両者の形式は決して衝突しない**。`cmd/tei/browse_synthetic_relation_shape_test.go` の `TestARelationIDAlwaysHasOneMoreSegmentThanItsParentDataID` が、参照Workspace の全 Data（2セグメント）と全関係（3セグメント以上・親接頭辞つき・Data id との重複なし）を走査して固定する。パーサがどちらかの形式を変えたらこの試験は FAIL して、browse not-asked の推論を測り直すように申告する。

### 入出力の拒否

- **Query が宣言していない入力・型に合わない入力・入力なし**は `INVALID_ARGUMENT` で拒否する（上の試験の `undeclared_and_missing_inputs_are_refused`）。**空の成功として返さない。**
- 参照Workspaceの browse Query `order_entry.recent_orders` は `from`（`std.datetime`）を取る。**私は実 CLI で、`from` を省くと `needs -input from=<value>`、暦日の綴りで渡すと `must be RFC3339 for type std.datetime` で拒否されることを確かめた。**

### CI

`.github/workflows/tei-browse-read-postgres-ci.yml` が **PR ごとに使い捨て PostgreSQL を立ててこの試験を走らせる**。DSN 未設定の SKIP を**失敗として扱う**（`--- SKIP` を grep して落とす）ので、**SKIP が成功に化けない**。

## 動く経路（3つ）

| 経路 | 何をするか |
| --- | --- |
| **製品CLI** `tei view -environment` | 上のとおり。#6817 以降。`browse` は `browseRead` で答える |
| **参照Consumer** `tools/reference-browse-read` | 一つの `browse` Pattern を一つのPostgreSQLから読む（`schemaVersion: tei.reference-browse-read.v0`、`-confirm-isolated` で使い捨てDBを要求）。**`tei` CLI ではない**ことを scope 文が明記している |
| **Driver 層** `ExecuteBrowseQuery` | `internal/driver/query_execution.go`。Query・Datasource・Executor を受け取って実行する |

**第一Web Target の `projectPattern`（`tools/reference-first-web-target/projection.go`）は `PatternBrowse` を持たない**（`PatternReference`・`PatternHeaderDetail`・`PatternCommand` の3 case だけ）。**`PatternBrowse` は同ファイルの `presentationCandidateFor` にだけ現れ、投影の分岐には無い。** つまり**第一Web Target は browse を投影しない**——これは**本節執筆時（2026年12月2日）から変わっていない**（2026年12月4日に読み直して確認）。

## 残っている制約

- **browse の読みは「関係の全件」を主張できない。** Query の WHERE を関係の保存と突き合わせていないので、**`coverage` は常に `partial`** である。header-detail の経路が `complete` を出せるのは、`covers` 宣言と実行 Query を同じトランザクションで照合しているため（[判断の文書](RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_DECISION_2026-11.md)§6）。**browse に同じ資格判定を足すかは決めていない。**
- **関係全体の規則は browse では答えない**（`notAsked` に理由付きで出る）。**ページの行で関係の規則に答えると、読者は関係についての答えと読む**ため。
- **Environment に browse 専用の binding 型は無い。** CLI は Environment の datasource binding と instance から executor を組み立てる（`ExecuteBrowseQueryInEnvironment`）。**参照Workspaceの `contract-query-executors/` が持つのは header-detail 用の3件だけ**で、browse 用のファイルは無い（`git grep browse -- reference/workspace/environments` が空）。

## 根拠

- `cmd/tei/cli_view_browse.go`（`browseRead` の型・常に partial・`notAsked` の理由）。
- `cmd/tei/cli_view.go`（`PatternKind` で分岐し、`browse` を `readBrowseRows` へ渡す）。
- `cmd/tei/browse_read_pg_test.go`（実DB試験。私がローカルで PASS を確認）。
- `cmd/tei/browse_not_asked_relation_real_db_test.go`（条件(2) の実DB試験。私がローカルで PASS を確認）。
- `cmd/tei/browse_synthetic_relation_shape_test.go`（Data id と関係 id の形式が決して衝突しないことを構文規則で固定）。
- `.github/workflows/tei-browse-read-postgres-ci.yml`（PR ごとの使い捨てDB、SKIP を失敗にする）。
- `internal/driver/query_execution.go` の `ExecuteBrowseQuery`。
- `tools/reference-browse-read/main.go`（参照Consumer の scope 文）。
- `tools/reference-first-web-target/projection.go`（`projectPattern` に `PatternBrowse` の case が無い）。

## 結論を出していない範囲

- **browse に `covers` 相当の資格判定を足すかは決めていない。** 足すなら「Query の WHERE が関係のどの条件に当たるか」を宣言する形が要り、それは ADR と Issue の範囲である。
- **第一Web Target が browse を投影しないことが正しいかは判断していない。** 事実として投影しない、と記録するだけである。
