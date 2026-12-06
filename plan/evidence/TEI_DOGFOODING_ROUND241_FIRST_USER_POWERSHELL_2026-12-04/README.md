# 初回利用者の環境（Windows・PowerShell）で手順0〜5を一続きに完走した（2026-12-04、第241ラウンド）

- 起票: **なし**（欠陥を1件も作らなかった回）。ただし**手順書の「PowerShell上での実行は未確認」という記述を、実測で置き換えた**（[#6822](https://github.com/hat47x/tei-platform/pull/6822) で統合済み）。
- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（main の検査を緑に戻した回）
- 状態: **`plan/NOW.md` 道2の「次の受入」— 初回利用者が自分の環境で完走する — を、Windows の PowerShell で満たした。**

## 1. 目的

`plan/NOW.md` 道2の次の受入は「**その一続きの試行を、初回利用者が自分の環境で完走する**」である。手順書 `docs/first-change.md` 自身も「初めてTEIを使う検収者が…手順0〜5を同じシェルで順に進める」と定め、「PowerShell上での実行は未確認である」と書いていた。**その未確認を、Windows の実環境で埋めた。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `4aa5206bef`（`origin/main`） |
| CLI実行物 | `go build -o tei.exe ./cmd/tei`（同じ Source から） |
| PostgreSQL | 17.12（Windows、`localhost:5432`） |
| データベース | `tei_first_run`（空から作成。手順0の DDL と seed だけで作った） |
| シェル | PowerShell 7（Windows） |
| 作業領域 | `%TEMP%\fr-ws-135656`（新規作成。参照Workspace の写し） |

**手順0〜5を、同じ1つのシェルから順に実行した。** 事前に編集した Workspace も、起動済み Web も使っていない。

## 3. 手順0: 表を作り、明細を入れる

**手順書の POSIX ブロックは PowerShell でそのままは動かない。** `>` が UTF-16LE（BOM付き）を書くため、

```text
psql:schema.sql:1: ERROR:  invalid byte sequence for encoding "UTF8": 0xff
```

で止まる。**手順書へ、出力を捕捉して UTF-8（BOMなし）で書く形を足した**（[#6822](https://github.com/hat47x/tei-platform/pull/6822)）。その形で実行:

```text
INSERT 0 3
INSERT 0 5
```

**受注3件・明細5行が入った。** 一時ファイルは終了時に削除した。

## 4. 手順1〜2: 写しを作り、明細を読む

作業領域を新規作成して参照Workspace を写し、`tei view` で受注1001を読んだ。**独立した期待 `testdata/destination-order-change/expected-before.json` と照合して食い違い0件。**

| 行（明細の主キー） | `quantity_positive` | 理由（Seed から手で決めた） |
| --- | --- | --- |
| 1 | `satisfied` | 数量 2 |
| 2 | **`not-satisfied`** | 数量 0 |
| 3 | `satisfied` | 数量 5 |

`line_number_unique` は **`not-satisfied`**（明細番号2が重複）。**手順3で足す `unit_price_positive` は、この時点では存在しない**ことも確かめた（編集前の答えに含まれない）。

## 5. 手順3: 規則を一つ足す

`application.tei` の登録先が**ちょうど1件**であることを先に確かめ、`unit-price.tei.md` を置き、Application へ1行足した。**`tei validate` は `ok`。**

## 6. 手順4: 確かめて、読み直す

**独立した期待 `expected-after.json` と照合して食い違い0件。**

| 行 | `quantity_positive` | `unit_price_positive`（手順3で足した規則） |
| --- | --- | --- |
| 1 | `satisfied` | `satisfied`（単価 100） |
| 2 | `not-satisfied` | `satisfied`（単価 250） |
| 3 | `satisfied` | **`not-satisfied`**（単価 0） |

**足した規則だけが答えを増やし、既存の答えは変わっていない。**

## 7. 手順5: Webの画面で同じ答えを見る

手順3の作業領域を第一Web Targetへ渡して起動し、**実PostgreSQL の同じ明細を画面で読んだ。**

- `GET /custom-submit` → **HTTP 200**（3214バイト）
- フォーム送信（`loginId`・`credential`・`from`・`row`）→ **HTTP 200**（20994バイト）

**受注1001（`Selected row` = 0）の画面:**

| 表示 | 値 |
| --- | --- |
| `sales.order_line.quantity_positive`（Line 1） | `not-satisfied` |
| `sales.order_line.unit_price_positive`（Line 2） | `not-satisfied` |
| `sales.order.lines.line_number_unique` | **`not-satisfied`** |
| `coverage` | `complete`（根拠: SQL が `where order_id = …` で読み、他の条件・LIMIT が無い） |

**受注1002（`Selected row` = 1）の画面:** `line_number_unique` は **`satisfied`**、`coverage` は `complete`。**手順書の記述と一致した。**

**画面の `validation-not-satisfied` は、受注1001がValidationで止まり Command へ進まないことを示す。** これは手順書の記述どおりで、**実DBの受注ステータスは変えていない**（この起動では業務書込み用の Store を渡していない）。

## 8. 何が「動く」ようになったか

- **Windows の PowerShell から、手順0〜5を同じシェルで完走できる。** 手順0だけ書き換えが要り、**その理由（UTF-16 BOM）と書き換え形は手順書に書いた。**
- **手順2・4の答えは、独立した期待ファイルと食い違い0件。**
- **手順5の画面に、手順3で足した規則の答えが増える。**

## 9. 未確認（正直な記録）

- **手順3の `awk` を使う POSIX ブロックは、PowerShell では動かない。** 私は**同じ3ファイル変更を PowerShell のコマンドで行い `tei validate` が `ok` になることまで確かめた**が、**`awk` を PowerShell へ移植した版は手順書に書いていない。**
- **PowerShell 7 で測った。** Windows PowerShell 5.1 は未確認。
- **画面の入力と送信は PowerShell から `Invoke-WebRequest` で行った。** **実Chrome の自動操作は別の試験**（`TestShippedWebPageShowsRealPostgresRowAnswers` 等）が担っており、**この記録はそれを代替しない。**
- **Owner による業務意味の受理、正式な Source 受理、Host の実行認可を代替しない。** 画面は手書きの参照フォームであり、TEI が画面自体を生成したわけではない。
- **受注確定・Commit・Receipt は確かめていない。** この構成では業務書込み用の Store を渡していないため、**受注の状態は合成**である。

## 10. 再現手順

```powershell
# 手順0（PowerShell の形）
$schema = Join-Path $env:TEMP 'schema.sql'
$sql = ./tei desired-schema -workspace reference/workspace -database sales_core -provider postgres -format sql
[System.IO.File]::WriteAllText($schema, ($sql -join "`n") + "`n", (New-Object System.Text.UTF8Encoding($false)))
psql $env:TEI_VIEW_PG_DSN -v ON_ERROR_STOP=1 -1 -f $schema `
  -f testdata/destination-order-change/seed-orders.sql `
  -f testdata/destination-order-change/seed.sql
Remove-Item $schema

# 手順1〜4 は docs/first-change.md のとおり（export を $env: に置き換える）
# 手順5
$env:TEI_WEB_READ_PG_DSN = $env:TEI_VIEW_PG_DSN
go run ./tools/reference-first-web-target -serve-read-from-db -diagnostic-unaccepted-source `
  -workspace $env:TEI_FIRST_WORKSPACE -application order_entry `
  -baseline-id B -baseline-revision (git rev-parse HEAD) -target-revision (git rev-parse HEAD) `
  -listen 127.0.0.1:8080
```
