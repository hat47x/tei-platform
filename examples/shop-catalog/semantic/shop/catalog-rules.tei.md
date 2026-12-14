# 価格は非負・在庫は非負

公開カタログが客に見せる価格と在庫について、业务上の取り決めをここに書く。

- **価格は0以上である。** 0円（税込み・割引後）は许されるが、負の価格は客に提示しない。
- **在庫は0以上である。** 0在庫は「品切れ」として提示する（0は数量として有効）。

どちらの規則も `positive` ではなく **宣言した Operator** `shop.non_negative` と、その実装
`tei.number.non-negative` の選択で表す。`positive` は「0より大きい」であり、価格0 synapseも
在庫0も不成立にしてしまうため使わない。

## 規則

```tei
namespace shop

operator shop.non_negative:
  takes value: number

rule shop.product.price_non_negative:
  shop.product.price is shop.non_negative

rule shop.product.stock_non_negative:
  shop.product.stock is shop.non_negative
```

<!-- tei: example of shop.product -->
| price | stock | shop.product.price_non_negative | shop.product.stock_non_negative |
| --- | --- | --- | --- |
| 1200 | 3 | satisfied | satisfied |
| 0 | 0 | satisfied | satisfied |
| -1 | 5 | not-satisfied | satisfied |
