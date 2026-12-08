# ETLの最初の一巡

この例は、入力TSVを宣言から読んで期待TSVと同じ結果にする、最小の一巡です。

## 1. 中身

```text
examples/etl-first-slice/
├── input/orders.tsv      入力（受注の明細）
├── workspace/            TEIの宣言だけを置いた作業領域
│   ├── tei.workspace.yaml
│   └── semantic/etl/order-row.tei
└── expected/order-summary.tsv  手で決めた期待（実装から独立）
```

## 2. 状態

**試験だけ。** この例は、参照実装 [`tools/reference-etl-batch-slice`](../../tools/reference-etl-batch-slice/README.md) によって実際に走ります。固定TSVを型付きで読み、`accepted` だけを通し（Filter）、通貨をJPYへ直し（Convert）、顧客ごとに数量と金額を集計して（Aggregate）、決定的な出力を書きます。

**実DB・外部API・メッセージからの取得は未実施**です。出力digestの一致は意味の受理でも業務確定でもありません。

## 3. 実行方法

リポジトリのルートから実行します。

```sh
go test ./tools/reference-etl-batch-slice -count=1

go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice \
  -workspace examples/etl-first-slice/workspace \
  -input examples/etl-first-slice/input/orders.tsv \
  -rates examples/etl-first-slice/input/rates.tsv \
  -rate-fiscal-year 2026 -rate-month 4 -rate-base-currency JPY \
  -out <書き込み先の空ディレクトリ> \
  -expected examples/etl-first-slice/expected/order-summary.tsv
```

`-workspace` は**この例の作業領域**を指します。`reference/workspace` は `etl.order_row` を宣言していないため使えません。`-rates` と基準期の三つも必須で、変換表無しの実行を既定にしません。

出力は `order-summary.tsv`（列順 `customer, quantity, amount_jpy`・LF改行・金額は十進scale 3）、`run.json`（段ごとの状態・件数・出所）、`manifest.json`（出力のSHA-256とmember集合）です。`order-summary.tsv` は上の `expected/order-summary.tsv` と全行一致します。

## 4. この例で確かめられること

- 列名を宣言した `semantic.Data` から読み、二つ目の列一覧を持たないこと。
- `accepted` 以外の行を通さないこと（入力の `draft` と `cancelled` は集計に入りません）。
- 通貨ごとの変換表でJPYへ直し、**変換できない通貨を0円へ置換しない**こと。
- 顧客ごとの数量・金額を、丸めを最後に一度だけ行って十進で出すこと。
- 空セル（NULL）・取得できなかった行・0件の成功を**別の結果**として返すこと。
- Workspaceが宣言した品質rule（`quantity_positive`）を読取った行に適用し、ゼロや負の数量で**要約を公開しない**こと。空セルは読取側の`undecided`のままで、0として評価されません。
- 出力を一時領域から公開し、途中で失敗したときに部分ファイルを残さないこと。

## 5. この例で確かめられないこと

- 実DB・REST/OData・メッセージからの取得。入力は固定のTSVだけです。
- チャンク・ストリーミング・差分・増分（設計上の比較のみ）。
- 再開・回復・外部Effect（W7）、EKI・既存Hostへの委任（W8）。
- CLIサブコマンド名は**正式採用していません**。実行入口は上の `go run` だけで、製品CLIの `acceptedCommands` には入れていません。

## 6. 関連する文書

- [実行できる例の入口](../README.md)
- [参照実装のREADME](../../tools/reference-etl-batch-slice/README.md)（変換段・規則・独立Expectedの詳細）
- [ETL・Batch設計](../../plan/design/ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md)（§12・§14のW1/W2/W3/W5）
- [TEIを動かす](../../docs/getting-started.md)
