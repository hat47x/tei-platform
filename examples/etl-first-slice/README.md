# ETL初回スライス（etl-first-slice）

固定のTSVを型付きで読み、Filter → Convert → Aggregate を通して決定的な出力ファイルを作る例です。**DB書き込み・外部API呼び出し・メッセージ送信は行いません。**

この例の入力は `input/orders.tsv`、期待する出力は `expected/order-summary.tsv` です。意味の宣言は `workspace/semantic/etl/order-row.tei` にあります。

## 何をするか

実行するのは [`tools/reference-etl-batch-slice`](../../tools/reference-etl-batch-slice/README.md) です。**このディレクトリは製品パッケージではありません。** 製品実装の代役ではありません。

## 実行

```bash
go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice \
  -input examples/etl-first-slice/input/orders.tsv \
  -expected examples/etl-first-slice/expected/order-summary.tsv \
  -workspace examples/etl-first-slice/workspace \
  -out /tmp/etl-first-slice
```

出力（要約・`run.json`・`manifest.json`）は `-out` で指定したディレクトリへ書かれます。

期待する出力の要点は `expected/order-summary.tsv`（4行）です。

| customer | quantity | amount_jpy |
| --- | --- | --- |
| ACME | 5 | 6600.000 |
| BETA | 1 | 1500.000 |
| DELTA | 2 | 90000.000 |
| GAMMA | 4 | 1600000.000 |

**状態: 試験だけ。** この例は合成の入力（固定TSV）で確かめており、実データベースや実画面では確かめていません。

## この例で確かめられること

- TSVのヘッダを、列名の第二の一覧ではなく `OrderRow` の属性宣言から読む
- `status == "accepted"` の行だけをFilterで通す
- `unit_price` を宣言した変換表（`rates-v1`）でJPYへ直す。**変換不能な通貨は `rejected` とし、勝手に0円または空文字へ置換しない**
- `customer` ごとの `quantity` 合計と `amount` 合計を、**通貨・精度を宣言した固定小数点数（scale 3）**で計算する
- 出力のSHA-256・入力revision・実行条件を `run.json`・`manifest.json` に残す

## この例で確かめられないこと

- **実データベースからの読み取り・書き込み**（`etl-first-slice` はPostgreSQLを使いません。使い捨てDBでの合否は未実施です）
- **製品CLIの `tei batch` 経由の実行**（`tei batch` は**未採用の候補名**で、この例は `go run` の関数を直接呼びます）
- **同じ業務応答を返す別イメージの拒否**（生成Artifactのbyte一致は要求しません）
- **並行実行・再試行・中断からの復帰**（一度きりの入力に対して一度だけ実行する形です）
- **入力の型検査が失敗したときの扱い**（空セルを「値なし（NULL）」として読み、型検査はせず結果を `undecided` にします。**空文字列の値はTSVでは表現できないため、`""` とNULLを同じに扱いません**）

## 宣言と実装の分担

`workspace/semantic/etl/order-row.tei` は**行の意味**を述べます。**どの行を残すか（Filter）・どの通貨表を使うか（Convert）・何でまとめるか（Aggregate）はこの宣言に書かれておらず**、`tools/reference-etl-batch-slice` の3段に固定されています。この分担は設計書 [ETL・Batch機能の合成設計](../../plan/design/ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md) §12・§14 の W1・W2・W3・W5 に対応します。
