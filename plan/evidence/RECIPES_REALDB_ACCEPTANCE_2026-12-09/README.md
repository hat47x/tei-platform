# 実PostgreSQL上の実Workspaceで `tei recipes` を検収する（2026-12-09）

- 対象: 標準Recipeの構成状態投影（[設計](../../design/STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md)）
- 位置づけ: **実行記録と実測**。Owner の意味受理・製品受入ではない。
- 対応: #1127（実DBでの標準CRUD）、#3796（標準構成の製品受入）の実DB側の一部
- 実行環境: Windows、Go 1.27.0、実HEAD `ae055f0d9` の worktree、実PostgreSQL 17.12（`localhost:5432`）

## 1. 何を検収したか

これまで `tei recipes` の検収は合成fixtureと参照Workspace（`reference/workspace`）で行ってきた。実DB受入を達成するため、**実PostgreSQLを必要とする実Workspace（`examples/stock-ledger`）で、同じ投影を検収した**。

stock-ledger は実DBのDDLを同じ宣言から生成する Workspace であり、実PostgreSQL上の実DB（`tei_stock_ledger_e2e`、使い捨て）に対して、実CLI（`tei view -environment`）の実DB受入試験が既にある（`cmd/tei/stock_ledger_pg_test.go`）。本記録は、その同じ実DB・同じWorkspaceに対して **`tei recipes` が何を返すか**を実測したものである。

## 2. 実行手順と生データ

| 手順 | 結果 |
| --- | --- |
| 使い捨てDB `tei_stock_ledger_e2e` を作成（Goドライバ経由、psql不要） | created |
| 実DB受入試験 `TestStockLedgerReadsRealPostgresThroughTheProductCLI` | **PASS（10.93秒・再実行 4.96秒、7サブテスト、SKIP なし）** |
| `tei recipes -workspace examples/stock-ledger` | `raw/recipes-stock-ledger.json` |
| 同コマンドの2回目 | `raw/recipes-stock-ledger-second-run.json` — **同一バイト（決定性）** |

SKIP は成功ではないという規則（stock-ledger README）に従い、DSN を設定して実行し、SKIP が残らないことを確かめた。

## 3. 実測

| 欄 | 実測 |
| --- | --- |
| 構成 | **4 Data すべて `usable`**（`stock.movement`・`stock.stock_count`・`stock.stock_item`・`stock.warehouse`） |
| 操作 | 計16件（各Dataに `list`・`read`・`create`・`update`） |
| `unreached` | 0件（このWorkspaceの宣言は、実DBのDDLに対応するpersistence mappingをすべて持つ） |
| `proposals` | 0件（届かなかった宣言がないため。空リストとして `[]` が返る） |
| `undeclared` | 1件 — `stock.warehouse` は宣言が無く、`summary.undeclared` に数えられている |
| 規則 | v6、`authorityLimits` 6語（`composition-status-is-not-execution-authority` を含む） |
| 決定性 | 2回実行で同一バイト |

## 4. この検収が示すこと

- **実DBのDDLと同じ宣言から読む実Workspaceで、`tei recipes` が機能する。** 合成fixtureだけではなく、実DBを必要とする実Workspaceでも同じ規則（v6）が同じ形で返る。
- **宣言が完全なWorkspaceでは、提案（`proposals`）が空になる**ことが正しい挙動である。届かなかった宣言がないのに提案を出すのは、読者を誘導するだけである。空リスト `[]` は「無い」という答えであり、欄の欠落ではない。
- **宣言の無いData（`stock.warehouse`）は `undeclared` として数えられる。** 導出はされるが設計が名指していないDataが報告から消えないことは、#7800までの「黙って消えない」規則と同じである。
- **実DBと実CLIの両方を通る一つの受入**で、投影が意味の正本（実Workspaceの宣言）と実DBの実体（DDL）の両方に結びつくことを確認した。

## 4.5 出荷例 `shop-catalog` でも同じ規則を検収（追記）

実DB契約を持つもう一つの実Workspace（出荷例 `shop_catalog`）でも同じ投影を検収した。`shop-catalog` は実DBを必要としないWorkspaceであるため、本検収の実DB部分と対になる、**実DBなしの実Workspace**での観測である。

| 欄 | 実測（`raw/recipes-shop-catalog.json`） |
| --- | --- |
| 構成 | **3 Data すべて `usable`**（`shop.order`・`shop.order_line`・`shop.product`） |
| 操作 | 計12件（各Dataに `list`・`read`・`create`・`update`） |
| `unreached` | 0件 |
| `proposals` | 0件 |
| `undeclared` | 0件（3 Data すべて宣言済み） |
| 決定性 | 2回実行で同一バイト |

**意味**: 2つの実Workspace（stock-ledger は実DB受入済み、shop-catalog は実DB契約を持つ出荷例）で、同じ規則v6が同じ形で返ることを実測。**宣言が完全なWorkspaceでは提案が空、宣言の無いDataは `undeclared` に数える**という規則の振る舞いが、Workspaceの違いで一貫している。
## 4.7 規則v7での再測定（2026-12-10追記）

規則が v6 から **v7**（`replacements`・`conflicts` を報告に加える）へ進んだ後、同じ2つの実Workspaceで同じ投影を再測定した。生データは `raw/recipes-stock-ledger-rule-v7.json` と `raw/recipes-shop-catalog-rule-v7.json`。

### stock-ledger（v7）

| 欄 | 実測 |
| --- | --- |
| 構成 | **5 Data すべて `usable`**（v6の4 Dataに、別の増分が足した `stock.reservation` が加わる） |
| 操作 | 20件 |
| `undeclared` | 2件（`stock.reservation`・`stock.warehouse`） |
| `replacements` | 5件 — 例: `stock.movement` の `read` は `stock_ledger.warehouse_movements` が、`create` は `stock_ledger.record_movement` が置き換える |
| `conflicts` | 2件 — 例: `stock_ledger.warehouse_movements` と `stock_ledger.warehouse_movements_list` が同じ `list` を双方主張し、この規則は選ばない |
| `gaps` | 1件 — `stock.reservation` に lifecycle 宣言が無い（`retire` / `missing-input`）。`nextStep` が同じ1件を名指す |
| 決定性 | 2回実行で同一バイト |

### shop-catalog（v7）

| 欄 | 実測 |
| --- | --- |
| 構成 | 3 Data すべて `usable`、操作12件 |
| `replacements` | 3件 — `shop.order` の `create` は `shop_catalog.submit_order` が、`shop.order_line` の `list`/`read` は `shop_catalog.order_record` が置き換える |
| `conflicts` | 2件 |
| 決定性 | 2回実行で同一バイト |

### 規則の進化が読みに足したこと

- **`replacements`**: 宣言が導出操作を置き換える対応が、操作面から写されて報告に載る。置換は導出操作を消さない（`authorityLimits` の `a-replacement-is-copied-from-the-operation-surface-and-does-not-remove-the-derived-operation` がその境界を明示する）。
- **`conflicts`**: 二つの宣言が同じ操作を主張したとき、この規則は選ばず、報告として運ぶ（`a-conflict-is-reported-and-never-resolved-by-this-projection`）。
- **`retire` gap と `nextStep`**: lifecycle 宣言の無い Data は「 lifeサイクルの宣言が無い 」という未入力のgapを名指し、次の一手として同じ1件を提示する。

状態（`usable`）とその境界（実行許可ではない）は v6 と変わらない。`authorityLimits` は8語に増え、境界の明示が広がっている。
## 4.8 実Workspaceを広げる: xtea-lowcode と etl-first-slice（2026-12-10追記）

2つの実Workspaceでの読みに加え、さらに2つの実Workspaceで同じ投影を測った。生データは `raw/recipes-xtea-lowcode-rule-v7.json` と `raw/recipes-etl-workspace-rule-v7.json`。

### xtea-lowcode（v7）— 境界語彙の全体が現れるWorkspace

| 欄 | 実測 |
| --- | --- |
| 構成 | 2 Data すべて `usable`（`sales.order`・`sales.order_line`）、操作8件 |
| `conflicts` | 3件 — 三つの宣言（`order_create`・`order_delete`・`order_record`）が同じ `read` を主張する **三重主張** を含む。規則は選ばず報告として運ぶ |
| `replacements` | 2件 |
| `gaps` | 5件 — interaction hooks を読まない `out-of-scope` ×3 と、lifecycle 宣言が無い `retire` / `missing-input` |
| `unreached` | 3件 — `customer.customer` と `sales.payment` ×2 の `no-persistence` |
| `proposals` | **2件の被覆順** — rank 1 は `sales.payment` の persistence（2宣言を解消）、rank 2 は `customer.customer` の persistence（1宣言を解消）。順位は被覆の広さの順で、`basis` が範囲を述べる |
| 決定性 | 2回実行で同一バイト |

`authorityLimits` は8語。**被覆順・置換・衝突・gap・未解決・次の一手の全語彙が、一つの実Workspaceで同時に現れる**のはこのWorkspaceが初めてである。

### etl-first-slice（v7）— 空の読みも正しい

| 欄 | 実測 |
| --- | --- |
| 構成 | 0件（空リスト）。このWorkspaceは ETL パイプライン例で、manifest は `workspace/` サブディレクトリにあり、宣言は recipes 規則が読む application/persistence の形を持たない |
| 決定性 | 2回実行で同一バイト |

空の読みは「無い」という答えであり、欄の欠落ではない。読み取り専用投影は、読む対象が無いWorkspaceでも失敗せず、空を返す。

### 4つの実Workspaceでの全体像

| Workspace | Data | usable | unreached | proposals | replacements | conflicts |
| --- | --- | --- | --- | --- | --- | --- |
| stock-ledger | 5 | 5 | 0 | 0 | 5 | 2 |
| shop-catalog | 3 | 3 | 0 | 0 | 3 | 2 |
| xtea-lowcode | 2 | 2 | 3 | 2 | 2 | 3 |
| etl-first-slice/workspace | 0 | — | 0 | 0 | 0 | 0 |
## 4.9 提案に従って宣言を一つ足す実測（2026-12-10追記）

xtea-lowcode の rank 2 の提案（`customer.customer` の persistence）に従って、**宣言を一つ足した**。読みが提案どおりに変わることを、before/after の生データで固定する（`raw/recipes-xtea-lowcode-before-customer-persistence.json` と `raw/recipes-xtea-lowcode-after-customer-persistence.json`）。

### 足した宣言

`databases/sales-core/persistence/customer.tei`（7行のpersistence mapping。既存の `customer.customer` 意味宣言を `xtea_customers` 表へ写す）と、`database.tei` への `uses semantic customer` の1行。**意味の再導出・SQLの手書き・既存宣言の書換えはしていない。**

### 読みの変化（提案どおり）

| 欄 | before | after |
| --- | --- | --- |
| `compositions` | 2 | **3**（`customer.customer` = `usable`、操作 list/read/create/update が導出） |
| `unreached` | 3件（customer_reference + payment ×2） | **2件**（payment ×2 のみ。`customer_reference` は提案どおり解消） |
| `proposals` | 2件（rank 1: payment、rank 2: customer） | **1件**（rank 2 を消費し、rank 1 の payment 提案が rank 1 に繰り上がる） |

### 検収した試験

| 試験 | 結果 |
| --- | --- |
| `TestXTEAExampleWorkspace` | PASS（初回は宣言の不備 — `uses semantic customer` の欠落 — を検出してFAILし、修正後にPASS。検査が機能した実測） |
| `TestXTEAExampleLifecycle` | PASS |
| `TestTheShippedExampleRunsDeclarationToDDLToWriteToReadToRowCheck`（実DB） | PASS — 宣言→DDL→書込み→読取り→行判定が、新しい `xtea_customers` 表を含めて通る |
| `TestTheShippedExampleAdoptsItsOwnTablesFromTheDatabase`（実DB） | PASS — テーブルのdrop リストに `xtea_customers` を追随させた後 |

「提案が指す宣言を一つ足すと、読みが提案どおりに変わり、4つの操作が導出される」——**提案→宣言→読みの変化のループ**が、最も複雑な実Workspaceで閉じた。
## 4.10 rank 1 の提案を消化: payment の persistence（2026-12-10追記）

xtea-lowcode に残っていた rank 1 の提案（`sales.payment` の persistence）に従って、persistence mapping を一つ足した。読みが提案どおりに変わり、**Workspace の未解決がゼロになった**。生データは `raw/recipes-xtea-lowcode-before-payment-persistence.json`（origin/main の状態）と `raw/recipes-xtea-lowcode-after-payment-persistence.json`。

### 足した宣言

`databases/sales-core/persistence/payment.tei` — `data Payment`（意味宣言は既存、`semantic/sales/order.tei` 内）を `xtea_payments` 表へ写す7行のmapping。`sales.order` への FK は意味宣言の `on-delete restrict` を写す。**意味の再導出・SQLの手書き・既存宣言の書換えはしていない。**

### 読みの変化（提案どおり）

| 欄 | before | after |
| --- | --- | --- |
| `compositions` | 3 | **4**（`sales.payment` = `usable`、操作 list/read/create/update が導出） |
| `unreached` | 2件（payment_create・payment_delete の `no-persistence`） | **0件** — 提案の `clears` が名指した2宣言が両方解消 |
| `proposals` | 1件（rank 1: payment） | **0件** — 最後の提案を消化 |

### 検収した試験

| 試験 | 結果 |
| --- | --- |
| `TestXTEAExampleWorkspace` / `TestXTEAExampleLifecycle` | PASS |
| `TestTheShippedExampleRunsDeclarationToDDLToWriteToReadToRowCheck`（実DB） | PASS |
| `TestTheShippedExampleAdoptsItsOwnTablesFromTheDatabase`（実DB） | PASS |
| `TestSaveUnitSavesAParentAndItsLinesOnTheShippedExampleMappings`（実DB） | PASS |
| 決定性 | 2回実行で同一バイト |

### 初期に起きた依存の失敗と修正

テーブルの drop リスト（`xtea_payments` が最後尾）では、`xtea_orders` の drop が payment の FK（`on-delete restrict`）に阻まれ（SQLSTATE 2BP01）、3つの実DB試験が落ちた。drop の順序を依存順（payments → customers → order_lines → orders）へ並べ替えて解消した。試験のリストは、宣言が DDL に足す表とその依存を追従して保持する必要があることの実測でもある。
## 5. この検収が示さないこと

- **実行許可。** `usable` は「`list` と `read` が導出された」以上の意味を持たない。`authorityLimits` の `composition-status-is-not-execution-authority` がその境界を明示する。
- **実DBへの書込み。** この検収は読み取り専用投影の実DB受入であり、書込みの実DB受入（`tools/reference-stock-movement-slice`、#7915のROS 2ノード経由の判定）は既存の別証拠と担当が異なる。
- **Owner の意味受理。** 宣言・DDL・実DBの業務上の正しさはOwnerが受理するもので、本検収は読み取り専用投影の振る舞いの範囲に限る。
- **実画面。** Workbench 画面への接続は別の増分（調査記録 `RECIPES_WORKBENCH_UI_SCOPE_SURVEY_2026-12-09.md` が範囲を確定済み）。
