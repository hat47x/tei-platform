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
| 105 | 5 | 2026-11-10 | なし | satisfied | 判定しない（`if present` を付けていないので undecided） |

## 一覧（`stock_ledger.low_stock`、`below=50`）

手持ちが50未満の在庫行を、全倉庫から手持ちの少ない順に並べる。

| 順 | 主キー | 倉庫 | on_hand | 手持ち非負 |
| --- | --- | --- | --- | --- |
| 1 | 13 | 1 | -15 | not-satisfied |
| 2 | 12 | 1 | 0 | satisfied |
| 3 | 21 | 2 | 40 | satisfied |

SKU の一意（倉庫ごとの関係全体の規則）と入出庫の2規則は、一覧の行からは答えず `notAsked` に入る。

## 物理制約による強制

`stock.warehouse.stock.sku_unique`（倉庫の中での SKU の一意）は、`UNIQUE ("warehouse_id", "sku")` でデータベースも拒否する。受入の試験は、使い捨てDBで次の二つを確かめ、取り消す。

- 倉庫1に2つ目の `SKU-A` を入れると、一意違反（SQLSTATE 23505）で拒否される。
- 倉庫1にしかない `SKU-B` を倉庫2に入れると、受け付けられる（規則より厳しくない）。

## 実DBでの受入

`cmd/tei/stock_ledger_pg_test.go` が、この `seed.sql` を実PostgreSQL（使い捨てDB）へ投入し、`tei view -environment` の行別三値と `expected.json` を照合する。DSN が無ければ SKIP し、SKIP は成功とみなさない。
