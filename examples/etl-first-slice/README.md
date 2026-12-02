# ETL・Batch の最初の縦断例

固定した小さなTSVを型付きで読み、**Filter → Convert → Aggregate** を実行し、決定的な出力と実行記録を書き出す例です。データベースも外部APIも使いません。

この例は、[ETL・Batch設計](../../plan/design/ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md)の§12と§14のW1・W2・W3・W5を、**参照実装**として一つにつないだものです。製品パッケージではありません。

## 何を確かめられるか

1. 宣言した意味（`etl.order_row`）でTSVのヘッダを読み、列名の一覧を二重に持たない。
2. `status == "accepted"` だけを通し、通らなかった行を理由コードつきで残す。
3. `unit_price` を通貨表 `rates-v1` で円へ直し、通貨ごとの顧客合計を出す。
4. 出力が入力から決まり、独立した期待ファイルと**完全に一致する**。
5. 出力と同じ試行に `run.json`（実行記録）と `manifest.json`（出力の照合値）が付く。

## 構成

```text
examples/etl-first-slice/
  input/orders.tsv               固定・合成の入力（7行）
  expected/order-summary.tsv     入力から手で決めた独立の期待（4行）
  workspace/semantic/etl/order-row.tei   1行の意味（列名を属性名にする）
  workspace/tei.workspace.yaml
```

**`expected/order-summary.tsv` は実装の出力から写したものではありません。** 入力の値と Filter・Convert・Aggregate の規則から手で決めています。だから照合が意味を持ちます。

## 実行する

リポジトリのルートから実行します。

```sh
go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice \
  -workspace examples/etl-first-slice/workspace \
  -input examples/etl-first-slice/input/orders.tsv \
  -out /tmp/tei-etl-out
```

WindowsのPowerShellでは、出力先だけ変えます。

```powershell
go run ./tools/reference-etl-batch-slice/cmd/tei-etl-batch-slice `
  -workspace examples/etl-first-slice/workspace `
  -input examples/etl-first-slice/input/orders.tsv `
  -out "$env:TEMP\tei-etl-out"
```

`-out` のディレクトリは、無ければ作られます。

## 期待する結果

`order-summary.tsv` は次の4行（ヘッダを含む）になります。

```text
customer	quantity	amount_jpy
ACME	5	6600.000
BETA	1	1500.000
DELTA	2	90000.000
GAMMA	4	1600000.000
```

**独立した期待ファイルと完全一致しました**（2026-12-03 実測、Windows 11 / go1.27.0）。金額は scale 3 の十進文字列で、丸めは最後に一度だけ行います。

標準出力のJSONには、次の値が入ります（実測）。

| 欄 | 値 |
| --- | --- |
| `ok` | `true` |
| `verdict` | `complete` |
| `mode` | `direct-go` |
| `ratesVersion` | `rates-v1` |
| `rulesVersion` | `etl-first-slice-rules/v0` |
| `inputDigest` | `sha256:218a123d…` |
| `outputDigest` | `sha256:725e637a…` |

`-out` には `order-summary.tsv`（99バイト）・`run.json`（1,449バイト）・`manifest.json`（585バイト）の3ファイルができます。

## 期待値の読み方

| 顧客 | 通る行 | quantity | 円換算の根拠 |
| --- | --- | --- | --- |
| ACME | O-1001（2×1500 JPY）と O-1002（3×1200 JPY） | 5 | 3000 + 3600 = 6600 |
| BETA | O-1003 のみ（O-1004は`draft`で落ちる） | 1 | 10 USD × 150 = 1500 |
| DELTA | O-1007 | 2 | 300 USD × 300 = 90000 |
| GAMMA | O-1005 | 4 | 2500 EUR × 640 = 1600000 |

O-1006 は `cancelled` なので落ちます。**落ちた行は理由コードつきで `run.json` に残り、黙って消えません。**

## この例で確かめられないこと

- 実DB・REST/OData・メッセージからの取得。入力は固定のTSVです
- チャンク・ストリーミング・差分・増分の処理
- 再開・回復・外部Effect（[#4411](https://github.com/hat47x/tei-platform/issues/4411)）
- EKI・既存Hostへの委任（[#4194](https://github.com/hat47x/tei-platform/issues/4194)）
- `tei batch` というCLIサブコマンド名の正式採用。候補名であり、`acceptedCommands` には入っていません
- Consumerによる実読取と、複数memberの原子的公開（[#2604](https://github.com/hat47x/tei-platform/issues/2604)）
- 製品CLIとしての受理、業務意味の受理、本番の完全性

この例のPASSは、**この固定入力に対するこの参照実装の出力が、手で決めた期待と一致したこと**だけを意味します。

## 確認

```sh
go test ./tools/reference-etl-batch-slice -count=1
go run ./cmd/tei validate -workspace examples/etl-first-slice/workspace
```

`validate` は `ok`（終了コード0）を返します（実測）。

## 関連する文書

- [参照実装の説明](../../tools/reference-etl-batch-slice/README.md)：三つの段の規則、完全性・順序・出所の扱い、二つの入口
- [実行できる例](../README.md)：ほかの例と、その順序
- [ETL・Batch設計](../../plan/design/ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md)：この例が実装する設計