# 標準型と保存の型の対応：実PostgreSQL 17.12 での往復

- 日付: 2026-12-05（JST）
- 対象: `main` `e75e5440b1`（`#6973` 統合後）。作業領域は `origin/main` の worktree。
- 実環境: PostgreSQL 17.12（Windows、`localhost:5432`、`postgres`）。**手元の PostgreSQL をそのまま使わず、専用DB `tei_typemap_probe` と `tei_roundtrip` を作って使い捨てた。**
- 目的: 対応表（`internal/typemapping`）が「試験だけ」から「実環境で観測」へ進めるかを確かめる。**意味の受理や製品受入ではない。**

## 1. 物理型→意味型（逆向き）を実スキーマで観測

`probe` 表を 12 種の列で作り、`tei db-introspect -provider postgres -dsn … -semantic` で投影した。

```sql
CREATE TABLE probe (
  id int8 PRIMARY KEY, day_col date, moment_col timestamptz,
  amount_col numeric(12,3), money_col money, truth_col boolean,
  code_col varchar(255), text_col text, json_col jsonb, bytea_col bytea,
  float_col float8, real_col real
);
```

| 物理型 | 投影された TEI 型 | 期待 |
| --- | --- | --- |
| `int8` | `std.integer` | 一致 |
| `date` | `std.date` | 一致 |
| `timestamptz` | `std.datetime` | 一致 |
| `numeric(12,3)` | `std.decimal` | 一致 |
| `money` | `std.decimal` | 一致（通貨単位は列に無い。表の `declared-convention` と同じ） |
| `boolean` | `std.boolean` | 一致 |
| `varchar(255)` | `std.text` | 一致 |
| `text` | `std.text` | 一致 |
| `jsonb` | `std.json` | 一致 |
| `bytea` | `std.binary` | 一致（保存の型を持たない記述） |
| `float8` | `db.unknown` | **一致。修正前は `std.decimal` と答えていた** |
| `real` | `db.unknown` | **一致。同上** |

**`float8`・`real` が `db.unknown` になることを実環境で確認した。** 数の読み手は二進浮動小数を拒否するので、`std.decimal` と答えるのは過大主張だった（`#6973` で修正）。

## 2. 意味型→物理型→意味型（往復）を実DLLで観測

1. 参照 Workspace から DDL を生成:
   `tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql` → 19 文。
2. 実 PostgreSQL の空DB `tei_roundtrip` へ適用（`psql -v ON_ERROR_STOP=1`、成功）。
3. 同じDBを `db-introspect -semantic` で読み戻した。

読み戻した 14 属性すべてが `std.*` で、`db.unknown` は 0 件。

| 列 | 読み戻した型 |
| --- | --- |
| `order_lines.order_line_id` / `line_number` / `order_id` | `std.integer` |
| `order_lines.quantity` / `unit_price` | `std.decimal` |
| `order_lines.item_code` / `orders.status` / `orders.external_id` | `std.text` |
| `order_lines.shipped_on` / `orders.ordered_on` | `std.date` |
| `orders.ordered_at` | `std.datetime` |
| `orders.total_amount` | `std.decimal` |
| `orders.customer_id` / `orders.order_id` | `std.integer` |

**意味型→物理型→意味型の一周で、どの列も `db.unknown` にならなかった。** ただし `std.money`（`orders.total_amount`/`order_lines.unit_price`）は `std.decimal` へ一般化されて戻る。対応表が `std.money` を `declared-convention`（通貨単位は列に無い）と書いていることと一致する。**往復は同一視ではなく引き戻しであり、money の単位は戻らない。**

## 3. 確認したこと / 確認していないこと

**確認した（実環境）**

- 物理型→意味型の投影が、実スキーマの 12 種の列で期待どおり。
- 浮動小数が `db.unknown` になること（修正の実環境での確認）。
- 参照 Workspace の DDL が実 PostgreSQL で適用でき、読み戻しで 14 属性が `std.*` になること。

**確認していない**

- 規則（`tei view`）がこれらの列から実際に判定を出すこと。今回は型の投影だけを観測した。
- `std.money` の通貨単位を保持する仕組み。列は単位を持たない。
- Oracle・SQLite での同じ往復。
- 対応表の全 96 組を実DBの列で作ったわけではない（12 種の代表列のみ）。
- 意味の受理、製品受入、Owner の確認。**この記録は「型の対応が実環境で観測できた」だけを言う。**

## 4. 使い捨てDBの後始末

`tei_typemap_probe`・`tei_roundtrip` は検証用に作った。検証後は残しても本番DBには影響しないが、再実行時に同名DBを作り直す手順を上に書いた。**既存DBは使っていない。**
