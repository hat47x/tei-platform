# Notebook Consumer Acceptance — 2026-12-15

## 実測した環境

- Windows、Go 1.27、`tei-conv2.exe`（branch `feat/notebook-convergence-20261214`、commit `b8ca77965e` 以降）
- Microsoft Excel（COM で起動）
- Microsoft Edge（`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`、headless）
- PostgreSQL 17（`C:\Users\yhata\AppData\Local\PostgreSQL\17\bin`、隔離クラスタを `.scratch/pg-nb/data` に作成、port 55432、IPv6 `::1`、trust 認証）
- LibreOffice / `soffice` / `psql` クライアントは PATH に無い（psql は PostgreSQL 同梱の絶対パスを使用）

生成物: `D:\GIT\hat47x\.scratch\nb-consumer`

```
tei notebook -file examples/notebook/orders.md \
  -xlsx data.xlsx -app app.html -pdf report.pdf
```

`data.xlsx` 5285 bytes、`app.html` 13851 bytes、`report.pdf` 4685 bytes、exit 0。

## 1. Real Excel（COM）

`Workbooks.Open(path, 0, ReadOnly=true)` で開き、次を読んだ。

- シート: `index`, `orders`, `big`, `by_region`（4枚）
- `by_region!A1` = `by_region`、`A2` = `application`
- `by_region` の `East` 行は 7 行目、`B7` = `165`

表示・編集・保存・印刷はしていない。開いてセルを読めることだけを確認した。
Excel の再計算・数式・書式・改ページの受領は未確認。

## 2. Real Edge（headless）

`msedge.exe --headless=new --dump-dom --virtual-time-budget=4000 file:///.../app.html`

DOM に次が現れた（JavaScript が実行されたことの観測）。

- `<select id="table-select">` に `orders`・`big`・`by_region` の 3 option
- `<tbody>` に `East/Alpha/120/2` 等 5 行
- 件数表示 `5 row(s)`
- 2 つの SVG 図（`Revenue by region`、`Amount vs quantity`）

対話操作（絞り込み入力・列ソート・CSV ダウンロード）は実行していない。
headless DOM の構造確認であり、人が操作した受領ではない。

## 3. Real PostgreSQL（隔離クラスタ）

`initdb --auth=trust -U postgres` で `.scratch/pg-nb/data` を作り、port 55432 で起動。
127.0.0.1:55432 は別クラスタが使用していたため、`::1` で接続した。

```sql
create table nb_sales(region text, amount numeric);
insert into nb_sales values ('East',10.5),('West',20),('East',4.5);
```

notebook:

```
tei notebook -db "postgres://postgres@[::1]:55432/postgres?sslmode=disable" \
  -eval 'rows = sql("SELECT region, amount FROM nb_sales ORDER BY region");
         total = sum(rows, amount);
         expect(total, 35, "pg total");
         rows'
```

結果: exit 0、`rows = table(3 rows, 2 columns)`、`total = 35`、`expect` true。
`DELETE FROM nb_sales` は字句検査で `sql(): only SELECT/WITH/EXPLAIN is accepted`（exit 2）。

実測中に `NUMERIC` 列が text として読まれ `sum` が失敗する不具合を見つけ、
列型（`DatabaseTypeName`）が数値型のときだけ文字列を数値へ変換する修正を入れた。
`TEXT` 列の `"007"` は text のままである（回帰試験 `TestDriverCellTypedReadsNumericTextAsNumber`）。
クラスタは実測後に停止した。

再実行路: `TEI_NOTEBOOK_PG_DSN=<disposable dsn> go test ./internal/notebook -run TestSQLPostgresReadsNumericColumns`
（環境変数が無い通常の `go test` では SKIP し、共有 DB を触らない）。

## 4. PDF

`report.pdf` は `%PDF-` で始まる 4685 bytes。日本語を含まない表なので組み込み書体で
生成できた。実 PDF 閲覧器・印刷・日本語フォントの受領は未確認。

## 5. 未確認（成功としない範囲）

- LibreOffice での表示・印刷（未導入）
- Excel での印刷・改ページ・書式
- 実 PDF 閲覧器・実プリンタ
- ブラウザでの人手の絞り込み・ソート・CSV ダウンロード
- `-xlsx-template` の `below` 配置・複数表・複雑な結合セル
