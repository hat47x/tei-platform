# 手順書が使う Workspace で、一つの宣言が何を買うかの実測（2026-12-11）

- 対象: 標準Recipeの構成状態投影（[設計](../../design/STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md)）
- 位置づけ: **実行記録と実測**。Owner の意味受理・Recipe の適用ではない。
- 実行環境: 実HEAD `495caeb9`、規則 v7、Windows、実CLI（`tei recipes`）
- 生データ: `raw/before-journey-workspace.json`・`raw/after-journey-workspace.json`（同じコマンドの2回実行で同一バイト）

## 1. 何を測ったか

初回利用者の手順書 [`docs/first-change.md`](../../../docs/first-change.md) が編集するのは `reference/workspace` である。この Workspace は複数の Application を持ち、宣言の届かない先（persistence mapping の無い `customer.customer`、効果を宣言しない capability）を含む。ところが手順書は `tei recipes` に触れておらず、**読者は編集を始める前に「いま何が届いていないか、次に一つ何を書けば増えるか」を読めない**。

本記録は、その Workspace 自体で投影を読み、**rank 1 の提案が名指す宣言を一つだけ足したときに読みがどう変わるか**を before/after で実測する。既存の `TestStandardRecipesOneDeclarationBuysOneFunction` は `repair_intake` 単一Applicationの最小差分（構成 0→1・操作 0→2）しか測っていない。本記録は手順書の実Workspace全体を測る。

## 2. before（`raw/before-journey-workspace.json`）

| 欄 | 実測 |
| --- | --- |
| `applications` | 2（`order_entry`・`repair_intake`） |
| `compositions` / `usable` | 2 / 2（`sales.order`・`sales.order_line`） |
| `unreached` | **3件** — `order_entry.submit_order`（`capability-without-effect`）、`order_entry.customer_reference` と `repair_intake.customer_reference`（`no-persistence`） |
| `proposals` | **2件**（rank 1: `customer.customer` の persistence・where `master_data`・2Application の宣言を解消、rank 2: `sales.order.submit` の effect） |
| `conflicts` | 2件（`sales.order_line` の二つの header-detail 宣言。規則は報告し、選ばない） |

## 3. after（`raw/after-journey-workspace.json`）— 宣言を一つ足しただけ

足したのは `databases/master-data/persistence/customer.tei` 一枚だけ（`persist master_data.customer` — 意味宣言は既存、表・列の対応だけを書く7行）。意味の再導出・SQL の手書き・既存宣言の書換えはしていない。

| 欄 | before | after |
| --- | --- | --- |
| `compositions` | 2 | **4** |
| `usable` | 2 | **4** — `customer.customer` が `order_entry` と `repair_intake` の**両方**で `usable`（各 `list`・`read` が導出） |
| `unreached` | 3 | **1**（残るのは `order_entry.submit_order` の effect だけ。提案の `clears` が名指した2件が解消） |
| `proposals` | 2 | **1**（rank 1 を消費し、effect の提案が rank 1 へ繰り上がる） |
| `conflicts` | 2 | **2**（宣言は衝突を解消しない — 規則は報告し、選ばない） |

**意味**: 一つの宣言が、**二つの Application に同時に機能を増やす**。これが「少量の宣言から実用的な機能を構築できること」の、手順書が使う Workspace での実測である。投影の提案は当て推量ではなく、**一つ書けば何が変わるかを先に述べる予測**として読める。

## 4. 機械で固定した同じ観測

| 層 | 試験 |
| --- | --- |
| 投影（Workspace 全体） | `internal/operations/recipe_journey_workspace_test.go` の `TestStandardRecipesReadsTheJourneyWorkspaceWhole`・`TestStandardRecipesTheJourneyProposalBuysTheNextFunction` |
| 実CLI | `cmd/tei/cli_recipes_test.go` の `TestRecipesCommand/journey_workspace_whole`（`-application` を付けない全体の読み） |
| Studio ホスト経路 | `internal/studiohost/recipe_view_journey_workspace_test.go`（Application ごとの読みと、同じ宣言後の変化。フィルタされた `basis` の範囲語も固定） |

## 5. この記録が示さないこと

- **実行許可**。`usable` は導出の読みであって、実行できることの証明ではない（`authorityLimits` の `composition-status-is-not-execution-authority`）。
- **Recipe の適用**。宣言を足す操作は [#5862](https://github.com/hat47x/tei-platform/issues/5862) の担当で、本記録は Workspace の写しに手で一枚足しただけである。
- **実DB・実Provider・画面・Owner の意味受理**。本記録は宣言を読む投影だけを測る。手順書の五段階（実PostgreSQL での読取り・規則追加・生成画面）は [docs/first-change.md](../../../docs/first-change.md) とその受入の担当範囲のまま。
- 表名・列名の対応（`public.customers`・`customer_name`）は**合成**であり、実DBにその表があることの証明ではない。
