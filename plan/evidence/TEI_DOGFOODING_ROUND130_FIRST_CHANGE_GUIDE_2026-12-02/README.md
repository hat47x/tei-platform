# docs/first-change.md の手順0〜4を、そのままの形で実行した（2026-12-02、第130ラウンド）

- 状態: **段階0〜4は通った。段階5（実Web）と実PostgreSQL以外の外部装置は未実行。**
- 前回: [第129ラウンド](../TEI_DOGFOODING_ROUND129_FIRST_CHANGE_WALKTHROUGH_2026-12-02/README.md)
- 結果: **手順書のコマンドを一字も変えずに、段階0〜4が完走し、期待した答えと一致した。**

## 1. 目的

**`plan/NOW.md` 道2の「次の受入」**は「その一続きの試行を、初回利用者が自分の環境で完走する」ことである。**私はその前提を確かめるため、公開手順を文書のコードブロックから抽出し、一字も変えずに実行した。**

**私は実装者であり、初回利用者ではない。** **したがってこの記録は「初回利用者の完走」の代わりにはならない。** **記録するのは「手順書がそのまま動くか」である。**

## 2. 固定した条件

| 要素 | 値 |
| --- | --- |
| Source | `b8e59fad9`（`origin/main`） |
| CLI | 手順書の `go build -o tei ./cmd/tei` で作成、`sha256:04f833db…` |
| Go | `go1.27.3 linux/amd64` |
| 環境 | `Linux 6.18.58.1-microsoft-standard-WSL2 x86_64` |
| psql | PostgreSQL 14.24（Ubuntu 22.04） |
| データベース | 使い捨て `tei_destination_order_e2e`（`127.0.0.1:55432`）。**実行前に `pg_tables` の件数が 0 であることを確かめた** |
| 作業領域 | `mktemp -d` に `reference/workspace` を複製（66ファイル） |

**手順書 `:9` は「試してよい空のデータベースを一つ作り」と明記している。私はその前提を実測で確かめてから開始した。**

## 3. 実行（すべて手順書の記述どおり）

### 段階0: DDL と種データ（`:20`〜`:31`

```bash
./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql > "$schema_sql"
psql "$TEI_VIEW_PG_DSN" -v ON_ERROR_STOP=1 -1 -f "$schema_sql" \
  -f testdata/destination-order-change/seed-orders.sql \
  -f testdata/destination-order-change/seed.sql
```

**exit 0。`INSERT 0 3`・`INSERT 0 5`。** **手順書 `:39` の「受注1001は3行、1002は2行、1003には明細がない」と一致した**（実測: `1001 has 3 rows` / `1002 has 2 rows`）。

### 段階1: 作業領域の複製（`:46`〜`:47`）

**`mktemp -d` に複製。66ファイル。** 手順書どおり。

### 段階2: 明細を読む（`:54`〜`:58`）

```bash
./tei view -workspace "$TEI_FIRST_WORKSPACE" -application order_entry \
  -pattern order_entry.order_lines -environment development \
  -input order_id=1001 -format json
```

**exit 0・2551バイト・stderr 空。`ok: true`、`rows: 3`。**

| 行 | quantity_positive |
| --- | --- |
| key 1 | satisfied |
| **key 2** | **not-satisfied** |
| key 3 | satisfied |

**手順書 `:60` の「数量0の明細（`key` 2）は `sales.order_line.quantity_positive` が `not-satisfied`」と一致した。**

### 段階3: 規則を一つ足す（`:70`〜`:139`）

**私は `docs/first-change.md` の「## 3.」節の `bash` フェンスをそのまま抽出し、`bash` で実行した。**

**手順書自身に「参照Workspace は言語設定を持つ」という注記（`:131`〜`:133`）があり、追記は冪等になっていた。**

**exit 0。`semantic/sales/` に `unit-price.tei.md` が加わった**（`order.tei`・`predicates.tei.md`・`unit-price.tei.md`・`validation.tei`）。

### 段階4: 確かめて読み直す（`:168`・`:173`）

```bash
./tei validate -workspace "$TEI_FIRST_WORKSPACE"
```

**exit 0、最後は `ok`。警告4件（Release契約の既知の3件と `RULE_PHYSICAL_ENFORCEMENT_UNDECLARED` 1件）。**

**段階2と同じコマンドを再度実行。** **手順書 `:173` の「数量0の明細（`key` 3）は `sales.order_line.unit_price_positive: not-satisfied`」と一致した。**

| 行 | unit_price_positive |
| --- | --- |
| key 1 | satisfied |
| key 2 | satisfied |
| **key 3** | **not-satisfied** |

**`key` が2から3へ移ったのは、追加した規則が `unit_price_positive` だからである。** **手順書の記述と一致する。**

## 4. 前回ラウンドとの差

**第129ラウンドは段階0・1・4のみで、段階2を「DB必須のため NOT RUN」としていた。** **今回はデータベースの前提を整えたので、段階0〜4のすべてが通った。**

## 5. NOT RUN

- **段階5（実Web）** — 実Chromeと `go run` を要する。私は実Chromeを駆動していない。
- **初回利用者による完走** — 私は実装者であり、この受入の対象ではない。
- **WindowsのPowerShell上での実行** — 手順書 `:9` が「PowerShell上での実行は未確認である」と明記しており、私も実行していない。

## 6. 所見

**手順書は、私が一字も変えずに実行して段階0〜4が通った。** **段階ごとの期待（1001が3行・1002が2行・`key` 2の `quantity_positive` が `not-satisfied`・追加後の `key` 3の `unit_price_positive` が `not-satisfied`）は、すべて実測と一致した。**

**残るのは、私ではない初回利用者が段階0〜5を自分の環境で通すことである。** **それはこの記録では代替できない。**

## 7. 位置づけ

**「手順書のコマンドを、そのままの形で実行した」記録である。** **段階0・1・2・3・4は通り、段階5と初回利用者の完走は未実行である。** **自動Chrome試験の成功は、初回利用者の完走の証明にならない（手順書 `:216` も同じことを述べている）。**
