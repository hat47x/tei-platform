# 手持ち数量は負でない

実地棚卸や入出庫の結果、手持ちが負になることはない。負の手持ちは、記録の
順序か数量の入力が誤っていることを示す。

## 規則

```tei
namespace stock

operator stock.non_negative:
  takes value: number

rule stock.stock_item.on_hand_non_negative:
  stock.stock_item.on_hand is stock.non_negative
```

<!-- tei: example of stock.stock_item -->
| onHand | stock.stock_item.on_hand_non_negative |
| --- | --- |
| 120 | satisfied |
| 0 | satisfied |
| -15 | not-satisfied |
