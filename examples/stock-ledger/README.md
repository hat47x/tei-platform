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

## 一つの Application、二つの Pattern

倉庫の業務を一つの Application `stock_ledger` にまとめ、関係ごとに header-detail Pattern を一つずつ持つ。

| Pattern | 読む関係 | 答える規則 |
| --- | --- | --- |
| `stock_ledger.warehouse_stock` | `stock.warehouse.stock`（在庫行） | 手持ちの非負、SKU の一意 |
| `stock_ledger.warehouse_movements` | `stock.warehouse.movements`（入出庫） | 数量は正、入出庫日は棚卸基準日より後でない |

一覧（browse Pattern）も一つ持つ。

| Pattern | 読む行 | 入力 |
| --- | --- | --- |
| `stock_ledger.low_stock` | 全倉庫の在庫行のうち、手持ちが `below` 未満のもの。手持ちの少ない順（同じなら主キー順） | `below`（`std.decimal`、例 `-input below=50`） |

一覧は Query が選んだ行なので、被覆は常に `partial` である。行ごとの規則（手持ちの非負）は答え、倉庫ごとの SKU の一意は一覧から決められないので `notAsked` に入る。

Application が使う規則のうち、読んだ行についての規則だけを答える。ほかの規則は答えず、`notAsked` に理由を付けて返す（`-format text` では `not-asked`、`-format html` では「尋ねなかった規則」）。たとえば在庫行の読取りでは、入出庫の2規則が `notAsked` に入る。

`tei validate` が `HEADER_DETAIL_BINDING_RULE_OTHER_RELATION` を出すのは、関係についての規則を、Application のどの header-detail Binding も読まない場合だけである。その規則はどの読取りからも答えられないためである。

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

## 発見した不足と、その後

この例の実装で見つけた標準機構の不足は [#6630](https://github.com/hat47x/tei-platform/issues/6630) に記録した。

- **一覧（browse Pattern）の実DB読み取り**: 解消した（#6817）。`tei view -environment` が browse Pattern も読む。
- **Relation Storage の列を含む複合一意制約**: 解消した（#6865）。上記の `(warehouse_id, sku)` を強制済みと認める。
- **一つの Application で複数の関係を読む**: 解消した。上記のとおり、各読取りは自分の関係の規則だけを答え、ほかは `notAsked` で返す。
- **`not-after` の `if present`**: 現行の意味を仕様として採る（[規則の読取りの設計 §19](../../plan/design/TEI_MD_RULE_READER_AND_CORE_STRUCTURE_DECISION_2026-11.md)）。`if present` を付けると、比べる相手に値がない記録は規則の対象外として成立し、付けなければ判定できない。この差は規則の近くの例の行で読めるようにし、`tei validate` が照合する（`semantic/stock/movement-date-rules.tei.md`）。
