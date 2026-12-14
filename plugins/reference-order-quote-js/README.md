# 引用のJS標本（`plugins/reference-order-quote-js`）

`reference.order.quote-lines/v1` を**JavaScript で独立に実装した読み取り専用の標本**です。
言語をまたいだ結果の一致を確かめるための比較資料であって、共通プラグイン ABI の提案ではありません。

## 挙動

- 標準入力から **carrier の要求 JSON** を1つ読み、標準出力へ **結果 JSON** を1つ書きます（改行区切り）。
- 要求の `schema` は `tei.reference.capability-transport-dispatch/v0`。contract 指紋・request/result 形の指紋・
  target・payloadCodec・provider（`pluginId` / `pluginVersion` / `implementationId` / `artifactDigest`）を照合し、
  1つでも食い違えば `status: "error"` を返します。
- 業務 JSON（`payload`）は **重複キーを拒否する独自パーサ**で読み、整数は `BigInt` で検証してから安全な `number` に落とします。
  `sku` 長は UTF-8 バイト長で判定します（JS の UTF-16 文字数ではない）。
- 失敗時は標準エラーへ固定文言を出して **終了コード 2**。要求・principal・資格情報は標準エラーへ出しません。

## 提供する情報

| 項目 | 値 |
| --- | --- |
| contract | `reference.order.quote-lines/v1`（指紋は `sha256:`） |
| plugin ID | `tei.reference.order_quote` |
| implementation | `order-quote.v1` |
| carrier | `transport.order_quote_carrier`（既存 `process-stdio-v1`） |
| target | `reference/order_entry` |

## 依存

Node.js だけで動きます。npm パッケージは不要です（`node:crypto` のみ使用）。

## 検査の検証方法

- 言語をまたいだ比較: `tools/reference-capability-transport/quote_go_js_vectors_test.go`
  （Go 実装と JS 実装の結果 digest と DispatchPlan を突き合わせる。正常8件・拒否15件の未受理契約への応答を含む）
- Go 側の実装: `plugins/reference-order-quote/`
- この標本の位置づけ・落とし穴・正例と負例の意味の**正本の説明**:
  [`reference/quote-cross-language/README.md`](../../reference/quote-cross-language/README.md)

この README は入口だけを示します。説明の正本は上の文書で、ここへ内容を複製しません。
