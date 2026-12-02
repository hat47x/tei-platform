# 固定TSVを読む最初のETL切片（Filter→Convert→Aggregate）

この例は、固定した小さなTSVを**型付きで読み**、`accepted`だけを通し、通貨をJPYへ直し、顧客ごとに数量と金額を集計して、決定的な出力ファイルを書く最初の切片です。設計は[ETL・Batch設計](../../plan/design/ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md)の§12・§14（W1・W2・W3・W5）に対応します。

必要なのは**Goの開発環境だけ**です。DB書込み・外部API呼出し・メッセージ送出は行いません。実行は一時領域へ書き、最後に公開します。

## 何がどこにあるか

```text
examples/etl-first-slice/
├── input/orders.tsv              固定の合成入力（6列・全行を宣言から読む）
├── expected/order-summary.tsv    手計算で固定した期待出力（実装出力から生成していない）
└── workspace/                    この例の意味だけを持つ最小の作業領域
    └── semantic/etl/order-row.tei  一行の意味（列名＝属性symbol・業務キー宣言）
```

`workspace/` は**意味だけ**を持ちます。どの行を通すか（Filter）、どの変換表を使うか（Convert）、何で集計するか（Aggregate）は`tools/reference-etl-batch-slice`の三つの段が決め、ここには書きません。

## 実行方法

リポジトリのルートから実行します。

```sh
go test ./tools/reference-etl-batch-slice -count=1

go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice \
  -workspace reference/workspace \
  -input examples/etl-first-slice/input/orders.tsv \
  -out <書き込み先の空ディレクトリ>
```

出力は`order-summary.tsv`（列順`customer, quantity, amount_jpy`・LF改行・金額は十進scale 3）、`run.json`（段ごとの状態・件数・出所）、`manifest.json`（出力のSHA-256とmember集合）です。同じ入力と同じ変換表の版からは同じ`order-summary.tsv`ができます。

期待値と実装の一致は[`tools/reference-etl-batch-slice`](../../tools/reference-etl-batch-slice/README.md)の`expected_test.go`が検査します。**期待値は実装の出力から作っていません。**手計算で固定し、実装がそれに一致することを確かめる形です。

## この例で確かめられること

- 列名を宣言した`semantic.Data`から読み、**二つ目の列一覧を持たない**こと。
- `accepted`以外の行を通さないこと。`draft`の行は集計に入りません。
- 通貨ごとの変換表でJPYへ直し、**変換できない通貨を0円へ置換しない**こと（拒否として返す）。
- 顧客ごとの数量・金額の合計を、丸めを最後に一度だけ行って十進で出すこと。
- 空セル（NULL）・取得できなかった行・0件の成功を**別の結果**として返すこと。
- 出力を一時領域から公開し、途中で失敗したときに部分ファイルを残さないこと。

## この例で確かめられないこと

- **実DB・REST/OData・メッセージからの取得**は未実施です。入力は固定のTSVだけです。
- チャンク・ストリーミング・差分・増分は設計上の比較だけで、この切片にはありません。
- 再開・回復・外部Effect（W7）と、EKI・既存Hostへの委任（W8）は未実装です。
- CLIサブコマンド名は**正式採用していません**。参照実装の実行入口は上の`go run`だけで、製品CLIの`acceptedCommands`には入れていません。
- 出力digestの一致は**意味の受理でも業務確定でもありません**。この例のPASSは製品受入ではありません。

状態の言葉は[例の一覧](../README.md#例ごとの状態の読み方)の三つ（**動く**／**試験だけ**／**未実装**）に従います。この例は**試験だけ**です（合成の固定入力と、実装から独立した期待値で確かめています）。
