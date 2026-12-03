# 在庫台帳（stock-ledger）の業務モデル

`examples/stock-ledger` は、受注とは別の業務を、TEIの既存の標準機構だけで実DBから読める形にする第2の業務アプリケーションである。

## 業務

倉庫の在庫を扱う。

- 倉庫 `warehouse` は、在庫行と入出庫の記録を持つ。
- 在庫行 `stock item` は、倉庫にある SKU ごとの現在の手持ち `on_hand` と引当 `reserved` を持つ。
- 入出庫 `movement` は、入庫・出庫を一件ずつ記録する。既存の記録は書き換えない。訂正は逆方向の記録で表す。
- 棚卸 `stock count` は、ある基準日の実地数量を記録する。

## 規則

| 規則 | 意味 | 判定の単位 |
| --- | --- | --- |
| `stock.stock_item.on_hand_non_negative` | 手持ちは負でない（0 は許す） | 行 |
| `stock.movement.quantity_positive` | 入出庫の数量は正（0 は許さない） | 行 |
| `stock.warehouse.stock.sku_unique` | 一つの倉庫の中で SKU は重複しない | 関係全体 |

`on_hand_non_negative` は、`positive` 述語ではなく、**宣言した Operator** `stock.non_negative` と、その実装 `tei.number.non-negative` の選択で表現する。`positive` は「0 より大きい」であり、手持ち 0 を不成立にしてしまうため使わない。

```text
namespace stock

operator stock.non_negative:
  takes value: number

rule stock.stock_item.on_hand_non_negative:
  stock.stock_item.on_hand is stock.non_negative
```

`tei.workspace.yaml` の `implementations:` が、この Operator に `tei.number.non-negative` を選ぶ。実装の選択は Workspace 側の判断であり、規則の意味は Operator の宣言に書く。

## 二つの Application

同じ `stock.warehouse` の関係を、**答える規則の集合によって二つの Application に分ける**。

- `stock_ledger` — 在庫行（`stock.warehouse.stock`）を読み、手持ちの規則と SKU の一意を答える。
- `stock_movements` — 入出庫（`stock.warehouse.movements`）を読み、数量の規則を答える。

**これは製品の制約から来ている。** `tei validate` は、Application が使う規則が、その Application のすべての header-detail Binding の関係から答えられることを要求する（`HEADER_DETAIL_BINDING_RULE_OTHER_RELATION`）。一つの Application に両方の関係を入れると、どちらかの規則が他方の関係では答えられないと判定される。規則の対象関係ごとに Application を分けるのが、現在の標準機構での正しい形である。

## 物理

同じ `stock_core` データベースに4表を持つ。

| 表 | 主キー | 備考 |
| --- | --- | --- |
| `public.stock_warehouses` | `warehouse_id` | |
| `public.stock_items` | `stock_item_id` | 倉庫の列は Relation Storage が持つ |
| `public.stock_movements` | `movement_id` | 倉庫の列は Relation Storage が持つ |
| `public.stock_counts` | `stock_count_id` | |

`stock.warehouse.stock` と `stock.warehouse.movements` の親キー列（`warehouse_id`）は、Persistence Mapping ではなく Relation Storage が持つ。これは参照Workspaceの `sales.order.lines` と同じ形である。

## 物理制約による強制

`stock.warehouse.stock.sku_unique`（倉庫の中で SKU が一意）は、データベースも重複を拒否する。`stock-item.tei` の Persistence Mapping が次の複合一意制約を持つ。

```text
unique stock_items_warehouse_sku_key {
    attribute stock.warehouse.warehouse_id
    attribute stock.stock_item.sku
}
```

倉庫の列（`warehouse_id`）は Persistence Mapping の列ではなく、Relation Storage が持つ。一意制約は Relation Storage の元の属性（`stock.warehouse.warehouse_id`）で名指す。`tei desired-schema` はこれを `UNIQUE ("warehouse_id", "sku")` にする。

`tei validate` は、規則の属性だけの一意制約か、規則の関係について Relation Storage が持つ親キーと規則の属性を合わせた一意制約を、強制済みと認める。それ以外の列を足した制約は認めない。

SKU 単独の一意制約は付けない。別の倉庫にある同じ SKU を拒否してしまい、規則より厳しくなるからである。`tei rule-constraint-plan` も、親キーを先頭に置いた `(warehouse_id, sku)` を提案する。

## 受入

`testdata/stock-ledger/` の Seed と独立 Expected を使う。

- `cmd/tei/stock_ledger_pg_test.go` が、使い捨て PostgreSQL に `desired-schema` の DDL と Seed を投入し、`tei view -environment` の行別三値・関係全体の答え・Coverage を `expected.json` と照合する。
- DSN 未設定なら SKIP する。**SKIP は成功ではない。** CI では DSN を設定して実行し、SKIP が残っていないことを確かめる。

### 手元で実行する

このディレクトリには**この例だけを動かす単体のコマンドがありません**。受入は `cmd/tei` の試験として書かれています。動かすには、次の三つを用意します。

1. **捨ててよい PostgreSQL のデータベースを一つ**。名前は `tei_stock_ledger_e2e` にします。試験はこの名前以外を受け付けません。
2. `TEI_VIEW_PG_DSN` にその接続文字列。
3. `TEI_VIEW_PG_CONFIRM_ISOLATED` に**同じデータベース名**。名前を二か所で突き合わせるのは、既存のデータベースへ誤って書き込む事故を防ぐためです。

```bash
createdb tei_stock_ledger_e2e
export TEI_VIEW_PG_DSN='postgres://<利用者>@localhost:5432/tei_stock_ledger_e2e?sslmode=disable'
export TEI_VIEW_PG_CONFIRM_ISOLATED=tei_stock_ledger_e2e
go test ./cmd/tei -run TestStockLedgerReadsRealPostgresThroughTheProductCLI -count=1 -v
```

WindowsのPowerShellでは、変数の入れ方が変わります。

```powershell
$env:TEI_VIEW_PG_DSN = 'postgres://<利用者>@localhost:5432/tei_stock_ledger_e2e?sslmode=disable'
$env:TEI_VIEW_PG_CONFIRM_ISOLATED = 'tei_stock_ledger_e2e'
go test ./cmd/tei -run TestStockLedgerReadsRealPostgresThroughTheProductCLI -count=1 -v
```

DSNを設定しない場合、試験は `TEI_VIEW_PG_DSN is unset; the stock ledger real PostgreSQL read was not run` で **SKIP** します（実測）。`ok` と出ても、実DBの読み取りは行われていません。

DDLとSeedだけを手で流したい場合は、`desired-schema` の出力を `psql` へ渡します。CLIの使い方は[TEIを動かす](../../docs/getting-started.md)の「PostgreSQLで期待状態と実際の状態を比較する」を参照してください。

## 使っていない標準機構（発見した不足）

- **一覧（browse Pattern）の実DB読み取り**: `tei view -environment` は header-detail Pattern だけを読み、browse Pattern は `Pattern ... は header-detail ではありません: browse` で拒否する。一覧を実DBから読む製品CLI経路は無く、参照ツール（`tools/reference-browse-read`）と第一Web Target だけが持つ。
- **Application を跨いだ規則の答え**: 一つの Application が複数の関係を持つと、規則の対象関係が揃わない限り `validate` が拒否する。現在は関係ごとに Application を分ける必要がある。
- **Relation Storage の列を含む複合一意制約**: 上記のとおり、規則の属性を完全一致でしか強制済みと認めないため、親キー列を含む一意性を物理制約で表せない。
