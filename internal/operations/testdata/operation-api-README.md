# 操作API投影の独立Expected

`operation_api_reference_update.json`は、`reference/workspace`の`order_entry.update.sales.order`について、`tei operation-api`が返すべき文書を**手で書いた**期待です。実装出力をそのまま保存したものではありません。

## 値の出所

| 期待中の値 | 読んだ場所 |
| --- | --- |
| 属性ID・型・物理列・格納型（`x-tei-attribute`・`x-tei-type`・`x-tei-column`・`x-tei-storage`） | `reference/workspace/persistence/order.tei`（列・格納・必須／任意）と`reference/workspace/semantic/sales/order.tei`（属性と型）、`semantic/customer/customer.tei`（`customer.customer_id`の別名） |
| 業務キー`order_id` | 同上の`primary-key sales.order.order_id`とDataの候補キー |
| 更新範囲`["sales.order.status"]` | `databases/sales-core/contracts/order.tei`の`write`宣言 |
| `worldFingerprint`・`modelRevision` | 既存の`tei operations`が同じWorkspaceについて返す値（新実装とは別のコマンド） |
| Workspace identity（名前・形式版・manifestのsha256） | 既存の`tei inspect`が同じWorkspaceについて返す値（新実装とは別のコマンド） |
| `basis` | 既存の`tei operation-contract`が返す値（新実装とは別のコマンド） |
| decimal／moneyを文字列にすること | 文書品質ではなく[NOWの「値の受渡し」](../../../plan/NOW.md)（十進数は文字で渡す） |

## この期待が固定しないこと

- **HTTPの経路・動詞・状態コード・認証方式は固定しません。** この操作は経路を宣言していないので、`paths: {}`と`x-tei-transport`の`not-derived`でその不在を表明します。経路を足す変更は、この期待ではなく受入の追加として扱ってください。
- 文書がOpenAPI 3.1の適合検査を通ったことは主張しません。`openapi`欄は書いた版を示すだけです。
- 構造（どの欄に何を置くか）は設計判断です。値は上表で独立に照合しましたが、構造そのものを別実装と突き合わせたわけではありません。**構造の妥当性はレビューで判断してください。**

## 更新するとき

Expectedを実装出力から作り直さないでください。上の表の出所を読み直し、差分が意味の変更か表示の変更かを判断してから書き換えます。出所の宣言が変わっていないのに期待だけが変わった場合、それは実装の退行です。
