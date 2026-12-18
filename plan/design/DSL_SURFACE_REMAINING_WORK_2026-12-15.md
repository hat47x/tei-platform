# DSL Surface 残作業の振り分け（2026-12-15）

- **位置づけ**: 提案。本worktreeで今できること／Owner判断が要ること／環境が要ることを分ける。
- 正本: [判断材料](DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md)、
  [実行記録](../../plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md)（reference 394 PASS）。

## A. 本worktreeで可能（判断なしで続けられる）

| 項目 | 内容 | 手段 |
| --- | --- | --- |
| A1 追随 | 最新mainへのrebaseと、製品側変化（builtin追加・parser/loader・coverage語彙）の検知 | `VocabularyDrift`・`TestProductBuiltinVocabularyIsClassified`・`TestReferenceCoverageVocabularyBoundary` |
| A2 再測定 | 差分ゼロ確認の1コマンド（`git fetch`→`rebase`→`go build ./cmd/tei`→`go run ./cmd/tei ael check -root . -format text`→`go test ./reference/tei-dsl-surface/... -count=1`→`go test ./cmd/tei -run "TestDsl|TestEveryReferenceFixture" -count=1`→`go test ./reference/... -count=1 -timeout 25m`→`go test ./tools/repository-plan-check -count=1`→`git status -sb`） | evidence §2.22 |
| A4 実演維持 | `tei validate -workspace fixtures/workspace-one-concept`→`ok`、`tei dsl -workspace … -rows … -decide demo.pair.qty_positive -json`→`satisfied`、`tei dsl -file fixtures/sales.demo.dsl -script <`:check`>`→`ok 3 checks`。加えて`TestProjectedOneConceptWorkspaceValidates`・`TestEveryReferenceFixtureProjectsToAValidWorkspace`・`TestShellRowsAndDecisionsMatchTheExpectedOutput` | evidence §2.24〜2.26 |
| A3 索引・記録の維持 | 計画索引・節索引・PASS数一元管理・判断材料ガード9本 | `plan-check`・`acceptance_brief_test.go` |
| A4 実演範囲の維持 | NOW 2・3・4の実演（判定・例照合・validate）が壊れていないこと | evidence §2.24〜2.26 |
| A5 委任の試行 | 独立作業の`subagent_oss`委任（成果は再測定してから採用） | 台帳「委任の実測」 |

## B. Owner判断が前提（実装を先取りしない）

| 判断 | 内容 | 材料 |
| --- | --- | --- |
| D1 | `tei dsl`のcatalogue掲載と`tei.cli.dsl/v0`契約 | brief §D1・drafts D1 |
| D2 | `.dsl`の製品Source化（Language Plugin経路） | brief §D2・drafts D2 |
| D3 | `per <relation>`の製品`semantic.Validation`運搬 | brief §D3・drafts D3 |
| D4 | Data表への修飾・Relation列（両側同時） | brief §D4・drafts D4 |
| D5 | `refutes/confirms on some rows`の適用範囲 | brief §D5・drafts D5 |
| D6 | `tei.*`namespaceのoperator宣言の可否 | brief §D6・drafts D6 |
| D7 | 例示表の不一致診断／operator契約例 | brief §D7・drafts D7 |
| B8 | スカラScopeの意味（製品設計に定義なし） | brief「スカラScopeは意味決定が前提」 |

## C. 環境・合意が前提（本セッションではNOT RUN）

| 項目 | 何が要るか | 記録 |
| --- | --- | --- |
| C1 実DB読取（NOW 1） | PostgreSQLの実DB・DSN・使い捨てクラスタ | evidence §2.24（`VIEW_FAILED`実測） |
| C2 生成Web（NOW 5） | Application/Query宣言＋実ブラウザ | evidence §2.24 |
| C3 意味受理・Grant・Provider選択 | Owner合意と製品の受理経路 | evidence §3 |
| C4 targetgen・Stage1→Stage2 | 製品経路と生成環境 | evidence §3 |
| C5 `cmd/tei`全件PASS | ブラウザツールチェーン等の環境 | evidence §2.18（環境依存FAIL） |

## 完了の定義（本Surfaceの範囲）

1. D1〜D7のうちOwnerが選んだものについて、**独立Expectedが先に落ちてから実装**され、
   置換/維持の整合とAEL・plan-check・PASS数一致が保たれている。
2. A1〜A4が各ラウンドで再測定され、記録と数値が一致している。
3. C1〜C5は**NOT RUN**として残り、成功と書かれていない。
