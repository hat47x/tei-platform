# 在庫台帳の受入に使う独立 Expected と、その根拠

`seed.sql` の行だけから手で決めた期待である。製品の判定出力から書き写していない。

## 倉庫1（`warehouse_id=1`）の在庫行

| 主キー | SKU | on_hand | 手持ち非負 | 意味 |
| --- | --- | --- | --- | --- |
| 11 | SKU-A | 120 | satisfied | 正の手持ち |
| 12 | SKU-B | 0 | satisfied | 0 は「負でない」を満たす |
| 13 | SKU-C | -15 | not-satisfied | 負の手持ちは規則に反する |

## 倉庫2（`warehouse_id=2`）の在庫行

| 主キー | SKU | on_hand | 手持ち非負 |
| --- | --- | --- | --- |
| 21 | SKU-A | 40 | satisfied |
| 22 | SKU-D | 75 | satisfied |

同じ SKU-A が倉庫1と倉庫2の両方にある。**倉庫をまたいだ重複は業務上正しい**（同じ商品を複数倉庫に持てる）ので、この2行はどちらも規則違反ではない。SKU の一意性は倉庫の中だけで意味を持つ。

## 入出庫（`stock_movements`）

| 主キー | 数量 | 入出庫日 | 棚卸基準日 | 数量は正 | 基準日より後でない |
| --- | --- | --- | --- | --- | --- |
| 101 | 30 | 2026-11-01 | 2026-11-30 | satisfied | satisfied |
| 102 | 0 | 2026-11-05 | 2026-11-30 | not-satisfied | satisfied |
| 103 | 12 | 2026-12-01 | 2026-11-30 | satisfied | not-satisfied |
| 104 | 15 | 2026-11-30 | 2026-11-30 | satisfied | satisfied（同じ日は「後」ではない） |
| 105 | 5 | 2026-11-10 | なし | satisfied | 判定しない（`if present` により undecided） |

## 物理制約で強制していないこと（未解決として記録）

`stock.warehouse.stock.sku_unique`（倉庫の中での SKU の一意）は、**宣言だけで、データベースは拒否しない**。理由は二つある。

1. 倉庫の列（`warehouse_id`）は Relation Storage が持ち、Persistence Mapping の列ではない。TEI の物理一意制約は Persistence Mapping の属性にしか付けられない。
2. `internal/validation/rule_physical_enforcement.go` の `constraintCovers` は「規則の属性と完全に同じ集合の一意制約」だけを強制済みと認める。`(warehouse_id, sku)` の複合一意制約を付けられても、この判定は「過剰」として受理しない。

そのため、**SKU だけの一意制約を付けると意味より厳しくなり**（別倉庫の同じ SKU を拒否してしまう）、付けてはいけない。この状態は `tei validate` が `RULE_PHYSICAL_ENFORCEMENT_UNDECLARED` の警告で示す。参照Workspaceの `sales.order.lines.line_number_unique` も同じ警告を受けており、既存の既知の制約である。

## 実DBでの受入

`cmd/tei/stock_ledger_pg_test.go` が、この `seed.sql` を実PostgreSQL（使い捨てDB）へ投入し、`tei view -environment` の行別三値と `expected.json` を照合する。DSN が無ければ SKIP し、SKIP は成功とみなさない。
