# 標準型と保存の型の対応：実PostgreSQL 17.12 での往復

- 日付: 2026-12-05（JST）
- 対象: `main` `e75e5440b1`（`#6973` 統合後）。作業領域は `origin/main` の worktree。
- 実環境: PostgreSQL 17.12（Windows、`localhost:5432`、`postgres`）。**手元の PostgreSQL をそのまま使わず、専用DB `tei_typemap_probe` と `tei_roundtrip` を作って使い捨てた。**
- 目的: 対応表（`internal/typemapping`）が「試験だけ」から「実環境で観測」へ進めるかを確かめる。**意味の受理や製品受入ではない。**

## 1. 物理型→意味型（逆向き）を実スキーマで観測

> **2026-12-07 追記**: この節は当時の表に基づく。その後6つの分類を訂正したため、**現行の main での再測を第 5 節に置いた**。`money` の行は第 5 節が訂正する。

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
| `money` | `std.decimal`（**2026-12-07 に誤りと判明。第 5 節を見る**） | 当時の表と同じ。**現行は `std.money`（保存の型なし）** |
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

- ~~規則（`tei view`）がこれらの列から実際に判定を出すこと~~ **2026-12-07 に解消**：`cmd/tei` の実DB試験（`TEI_VIEW_PG_DSN` を設定して走らせると 87 本のうち 59 本が動く）が実PostgreSQLの行から規則の判定を出す。ただし**この対応表が選んだ保存の型で作った列**に対する判定は、まだ測っていない（試験は `cmd/tei` が自分で作った列を使う）。
- `std.money` の通貨単位を保持する仕組み。列は単位を持たない。
- Oracle・SQLite での同じ往復。
- 対応表の全 96 組を実DBの列で作ったわけではない（12 種の代表列のみ）。
- 意味の受理、製品受入、Owner の確認。**この記録は「型の対応が実環境で観測できた」だけを言う。**

## 4. 使い捨てDBの後始末

`tei_typemap_probe`・`tei_roundtrip` は検証用に作った。検証後は残しても本番DBには影響しないが、再実行時に同名DBを作り直す手順を上に書いた。**既存DBは使っていない。**

2026-12-07 の再測（第 5 節）で使った `tei_recon_probe` も同じ扱いで、測後に削除した。**既存DBは使っていない。**

## 5. 2026-12-07 の再測（表の6つの訂正を反映した状態で）

**この記録の第 1 節は 2026-12-05 時点の表に基づいており、その後6つの分類が訂正された。** 現行の main で測り直した結果をここへ残す。第 1 節の `money` の行（`std.decimal` と書いていた）は**この節が訂正する**。

- 対象: `main` `08621f76d3`（`#7477` 統合後）。
- 実環境: PostgreSQL 17.12（Windows、`localhost:5432`）。専用DB `tei_recon_probe` を作って使い捨てた（測後は削除）。
- 測り方: 15 種の列を持つ `probe` 表を作り、`tei db-introspect -provider postgres -dsn … -semantic` で投影した。

```sql
CREATE TABLE probe (
  id int8 PRIMARY KEY, day_col date, moment_col timestamptz,
  amount_col numeric(12,3), money_col money, truth_col boolean,
  code_col varchar(255), text_col text, json_col jsonb, json_text_col json,
  bytea_col bytea, float_col float8, real_col real, char_col char(10),
  ci_col citext
);
```

| 物理型 | 投影された TEI 型 | 表の主張 | 一致 |
| --- | --- | --- | --- |
| `int8` | `std.integer` | `std.integer` | 一致 |
| `date` | `std.date` | `std.date` | 一致 |
| `timestamptz` | `std.datetime` | `std.datetime` | 一致 |
| `numeric(12,3)` | `std.decimal` | `std.decimal` | 一致 |
| `money` | **`std.money`**（保存の型なし） | `std.money` | **一致（第 1 節の `std.decimal` は誤りだった）** |
| `boolean` | `std.boolean` | `std.boolean` | 一致 |
| `varchar(255)` | `std.text` | `std.text` | 一致 |
| `text` | `std.text` | `std.text` | 一致 |
| `jsonb` | `std.json` | `std.json` | 一致 |
| `json` | `std.json` | `std.json` | 一致 |
| `bytea` | `std.binary`（保存の型なし） | `std.binary` | 一致 |
| `float8` | `db.unknown` | 答えない | 一致 |
| `real` | `db.unknown` | 答えない | 一致 |
| `char(10)` | `std.text`（保存の型なし） | `std.text` | 一致 |
| `citext` | `std.text`（保存の型なし） | `std.text` | 一致 |

**15 種すべてが表の主張と一致した。** `money`・`char`・`citext`・`json` の4つは、第 1 節を書いた後に実測で分類を訂正した対象である（`#7332`・`#7441`・`#7467`・`#7425`）。

**この節が言うこと**：表の主張と実環境の投影が一致する。**表の意味の分類（`exact`・`declared-convention` など）が正しいことは、この投影では確かめられない** — 投影は「どの意味型と読むか」を答えるだけで、「その値が書いたとおりに戻るか」は言わない。後者は [`internal/typemapping` の台帳](../../design/STANDARD_TYPE_STORAGE_CORRESPONDENCE_2026-12.md)にある測定が担う。

**この節が言わないこと**：規則（`tei view`）の判定、Oracle・SQLite、意味の受理。
