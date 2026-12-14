# DSL Surface のOwner判断サマリ（2026-12-15・1ページ）

- **位置づけ**: 判断材料（提案）。採用・受理・catalogue掲載・`.dsl`製品入力化を決めるものではない。
- **正本**: 詳細・根拠・影響・選択肢は
  [DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md](DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md)。
  実行記録は [evidence/P0_4_DSL_SURFACE_2026-12-13](../../plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md)（413 PASS）。
- **状態**: D1〜D7は**すべて未判断**。検証の信頼性は[DSL_SURFACE_VERIFICATION_RELIABILITY_2026-12-15.md](DSL_SURFACE_VERIFICATION_RELIABILITY_2026-12-15.md)。
- **残作業の振り分け**: [DSL_SURFACE_REMAINING_WORK_2026-12-15.md](DSL_SURFACE_REMAINING_WORK_2026-12-15.md)（本worktreeで可能A／Owner判断B／環境前提C）。
- **継続台帳**: [DSL_SURFACE_CONTINUATION_GOAL_2026-12-14.md](DSL_SURFACE_CONTINUATION_GOAL_2026-12-14.md)（受入条件・製品変化の検知・委任の実測）。
- **提示前チェック**: [DSL_SURFACE_OWNER_HANDOFF_CHECKLIST_2026-12-15.md](DSL_SURFACE_OWNER_HANDOFF_CHECKLIST_2026-12-15.md)（10項目）。判断後の下書きは[DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md](DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md)。本Surfaceはread-only観測路であり、意味受理・Grant・実DB・
  Stage1→Stage2のいずれでもない。

## 判断一覧（何を決めるか・選ぶと何が起きるか）

| # | 決めること | 選択肢（A／B／C） | 選んだ場合に起きること | 根拠の所在 |
| --- | --- | --- | --- | --- |
| D1 | `tei dsl`を`tei commands`の選択的read-only公開へ含めるか | A: 含める／B: 含めない（現状） | Aは`tei.cli.dsl/v0`のJSON契約を先に固定する必要。Bは「全コマンド一覧ではない」文書記述と整合 | brief §D1 |
| D2 | `.dsl`を製品Workspaceの正式Sourceにするか | A: 採用／B: 参照のみ（現状） | AはLanguage Plugin経路の採用（設計は**評価待ち**・#988）。Bは`.dsl`が製品入力にならない | brief §D2 |
| D3 | row-scopeの`per <relation>`を製品へ運搬するか | A: 製品`Validation`へscope追加／B: 参照のみ（現状） | Aは評価・生成・画面へ波及する大きめの変更。Bは射影でscopeが空 | brief §D3 |
| D4 | Data item tableへ修飾・Relation列を追加するか | A: 両側同時に拡張／B: 現状の5列 | 製品`ParseDataTable`は**5列**（description/display含む）を既に受理し参照も対応済み。Aは両側の独立Expectedが前提 | brief §D4 |
| D5 | `refutes/confirms on some rows`をper-record operatorでも許すか | A: 全行読み入力を必須化／B: 参照の拡張を残す | 製品設計は「行すべてを読む入力を持つOperatorが…」と定義し**Aが設計意図に沿う**。policy自体はrow-scoped実証が残る | brief §D5 |
| D6 | `tei.*`namespaceのoperator宣言をsource内で許すか | A: 宣言idをsource namespaceへ限定／B: 標準名宣言を許す（現状） | 製品は「修飾名は宣言namespace内」。Aは集約fixtureの宣言形を変え、射影拒否は実装未提供へ移る。残る論点は**集約族をReference固有のまま置くか**（#988） | brief §D6 |
| D7 | 例示表の独立執筆と「期待vs実装」不一致の扱い | A: 不一致診断を参照へ／B: 射影層に置く／C: 契約例を宣言へ追加 | A/Bは診断の置き場所。Cは新構文で製品`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`と同じ意味を参照に持たせる | brief §D7 |

## 未判断のまま残る帰結（すべて現状で確認済み）

- 本Surfaceは**read-only観測路**のまま（`tei dsl`は`tei commands`に出ない・製品は`.dsl`を読まない）。
- 製品`tei validate`を通るのは整えた射影Workspaceまで。意味受理・実DB・Grant・Provider選択・
  Stage1→Stage2・`targetgen`は**NOT RUN**。
- 全fixture横断テストが、製品側の拒否を**理由文字列つきで境界として固定**している
  （grouped射影／実装未提供／namespace外宣言／rule 0件／refuteのall-row要求／rules-only fixture）。
- `ProjectabilityBoundaries`とShell`:check-projectability`で、D5/D6に該当する宣言を
  **その場で列挙**できる（判断の対象集合を見ながら決められる）。

## 決めた後にこちらが行うこと

1. 受入条件を**実装から独立したExpected**として書き、該当テストを先に落としてから実装する。
2. 意味受理・実DB・対外公開を伴う場合は、[ADR-0035](../../plan/adr/0035-autonomy-levels-and-verification-packets.md)に従う。
3. 判断を`plan/NOW.md`の到達点（初回利用者の5ステップ）との関係で記録する。


## 判断前確認（1コマンドずつ、2026-12-15実測済み）

判断の前に、対象を実物で確認できる。すべてread-only（受理・掲載・運搬は変えない）。

| 判断 | コマンド | 期待 |
| --- | --- | --- |
| D1 | `tei commands` | 出力に`dsl`が無い |
| D2 | `tei validate -workspace <dir>`（`.dsl`だけを置いたWorkspace） | `WORKSPACE_DECLARES_NO_MODEL_ELEMENTS`警告・exit 0（読まない） |
| D3 | `tei dsl -file fixtures/concepts.demo.dsl -project` | 印字に`per`が残る。製品再読では`ScopeRelation`空・`E_RULE_SCOPE` |
| D4 | `tei dsl -file fixtures/data-table-columns.tei.md -project-native` | description/display/requiredが投影。列外`value`は`unknown column`で拒否 |
| D5 | `tei dsl -file fixtures/sales.partial.dsl -check-projectability` | `E_PRODUCT_RULE_ROW_FLAG`・exit 1 |
| D6 | `tei dsl -file fixtures/aggregates.demo.dsl -check-projectability` | `E_PRODUCT_NAMESPACE`・exit 1 |
| D7 | `tei dsl -file fixtures/sales.demo.dsl -script <:checkを含むscript>` | 正しい表は`ok 3 checks`、反転表は`mismatch …` |

詳細と出力全文は[実行記録](../../plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md)の§2.26・§2.32・§2.33にある。

## 判断を記録する書式（コピー用）

判断材料の該当節へ、次の形で1件ずつ追記する（他のDの「未判断」はそのまま残す）。

```text
D<n>: 決定
- 決定日: YYYY-MM-DD
- 判断者: <owner>
- 選んだ選択肢: A / B / C（選んだ番号と1行の内容）
- 理由: <根拠となった材料・実測>
- 受入条件の写し先: <設計文書の節・Draftsの項目>
- 置換対象 / 維持: <Draftsに列挙した既存テスト>
- 確認: `ael check` clean・`repository-plan-check` exit 0・PASS数一致
```

記録後は次の順で行う: ①受入条件を独立Expectedとして追加（先に落とす）→②実装→③置換/維持テストの更新→
④[作業手順](DSL_SURFACE_POST_DECISION_PROCEDURE_2026-12-15.md)の完了条件→⑤サマリの状態欄を「判断済み」へ変更。
## `plan/NOW.md` の到達点との対応（判断の優先順位づけ用）

NOWの5ステップに対し、各判断がどこで効くかを1行で示す。

| NOWステップ | 効く判断 | 現状 |
| --- | --- | --- |
| 1. 実DBから受注明細を読む | D3（scope運搬）・Application/DB・実DB環境 | 射影はApplication宣言を持たず`tei view`は`VIEW_FAILED: application demoがありません`（実測）。実DBはNOT RUN |
| 2. 行ごとに規則の答え | D5（per-recordの適用モデル） | 参照CLI観測路で実演可（射影Workspaceと`.dsl`の両方で三値判定）。製品経路の実DB行はNOT RUN |
| 3. 規則を1つ追加し例を添える | D7（例示表・不一致診断） | 参照側で実演可（`:check`が`ok 3 checks`／反転表で`mismatch`）。契約例は未実装・製品受理は別 |
| 4. `tei validate`が通る | D2（`.dsl` Source化）・D1（catalogue） | 射影Workspaceでvalidate通過を実測済み |
| 5. 生成Webで同じ答え | D3・D4（生成・画面への波及）・Application | 未接続（NOT RUN）。`tei view`の前提はステップ1と同じ（実測） |

## 改訂と再測定（経年管理）

- **最終確認日**: 2026-12-15（AEL check clean、reference 413 PASS）。
- **再測定の手順**（各項目に記載のコマンドを実行し、値をこの文書とbriefへ反映する）:
  1. `git fetch origin main && git rebase origin/main && go build ./cmd/tei`
  2. `go run ./cmd/tei ael check -root . -format text`（cleanを確認）
  3. `go test ./reference/tei-dsl-surface/... -count=1`（PASS数を確認）
  4. `go test ./reference/... -count=1 -timeout 25m`（exit 0を確認）
  5. `go test ./cmd/tei -run "TestDsl|TestEveryReferenceFixture" -count=1`
- **改訂の規則**: 判断が入った項目は「未判断」を外し、受入条件を独立Expectedとして書き、
  `TestAcceptanceBriefDecisionsRemainUndecided`を同じ変更で更新する（未判断の暗黙変更を防ぐガード）。

