# ETL 最初の一区切り（固定 TSV → Filter → Convert → Aggregate）

[ETL・Batch 設計](../../plan/design/ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md) §12 の「最初の縦断実装」と §14 の W1・W2・W3 を、**一つの例として通せる形**にした最小の作業領域です。固定した小さな TSV を型付きで読み、Filter → Convert → Aggregate を実行して、決定的な出力ファイルと `run.json`・`manifest.json` を書きます。

**この例は製品の受理・実行・網羅性を主張しません。** ここでの成功は、参照実装がこの一例を通せたことだけを意味します。DB 書き込み・外部 API 呼出し・メッセージ送信は行いません。

## 何を作らないか

- 第2の Reader 型・第2の型システム（読み取りは `encoding/csv` と `semantic.Data`/`Attribute` の宣言に照合）
- 第2の実行エンジン・第2の集計エンジン（Filter/Convert/Aggregate は [`tools/reference-etl-batch-slice`](../../tools/reference-etl-batch-slice/README.md) の3段に固定）
- 第2の Journal 形式（`internal/runlog.File` をそのまま使う）
- 第2の Manifest 正本（`internal/artifact.NewManifest` の形を読み、`Manifest` の同名値で表す）

## 構成

```text
examples/etl-first-slice/
├── input/orders.tsv              固定の入力（7行）
├── expected/order-summary.tsv    独立して手で決めた期待（4行）
└── workspace/
    ├── tei.workspace.yaml
    └── semantic/etl/order-row.tei  1行の意味を宣言する
```

`workspace/semantic/etl/order-row.tei` は **1行の意味**だけを宣言します。**どの行を残すか**（Filter）・**どの通貨表を使うか**（Convert）・**何でまとめるか**（Aggregate）はこの宣言ではなく、`tools/reference-etl-batch-slice` の3段が持ちます。意味の宣言と処理の宣言を混ぜないための分け方です。

## 入力（7行）

| 列 | 型宣言 | 根拠 |
| --- | --- | --- |
| `order_id` | `std.identifier` | 各行を一意に識別する業務キー |
| `customer` | `std.identifier` | 集計の Group Key。空は `rejected` |
| `status` | `std.code` | `accepted` だけを Filter で通す（大文字小文字は区別する） |
| `quantity` | `std.integer` | 整数。負値は受け取るが**型では弾かない** |
| `unit_price` | `std.decimal` | 十進数。指数表記は拒否 |
| `currency` | `std.code` | `JPY`/`USD`/`EUR`。未宣言は `rejected` |

**空文字と NULL と未取得を区別します。** TSV の空セルは「値がない（NULL）」として読み、型検証はせず、その行の結果を `undecided` にします。取得できなかった行（Reader 失敗）は「1件の成功」ではなく `unavailable` として返します（§11）。

読取結果は件数だけでなく、**網羅性**（`complete` / `partial` / `unavailable`）・**順序検証**（`source-order`）・**Source Revision**（行 SV バイトの SHA-256）を持ちます。重複した型不一致などを検出した行は、**行番号と理由コードだけ**を残し、セルの値を持ちません。

## 期待（独立に手で決めた4行）

`expected/order-summary.tsv` は**実装を動かす前に**手で決めた値です。実装の出力を写していません。

```text
customer	quantity	amount_jpy
ACME	5	6600.000
BETA	1	1500.000
DELTA	2	90000.000
GAMMA	4	1600000.000
```

`status` が `accepted` の行だけが残り（`draft`・`cancelled` は落ちる）、通貨は JPY 建てに換算され、`customer` ごとに `quantity` が合計されます。

## 実���と確認

```bash
# 3段の参照実装を、この例の入力と期待で実行する
go test ./tools/reference-etl-batch-slice/ -count=1

# 1行の意味の宣言が読めることを確かめる
go run ./cmd/tei validate -workspace examples/etl-first-slice/workspace
```

## 限界

- **7行の固定入力だけ**を通します。列の追加・型の変更・別の区切り文字は試していません。
- 換算は**固定のレート表**で、外部から取得しません。`expected` の JPY 値はその表に依存します。
- **DB・外部 API・メッセージ送信は行いません。** ここで PASS しても、製品の実行経路が動く証拠にはなりません。
- 部分適用・再開・冪等な再実行は扱いません。

関連: [#4410](https://github.com/hat47x/tei-platform/issues/4410)（ETL・Batch 機能合成の設計と段階実装）
