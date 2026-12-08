# 棚卸の実地数量は負でない

棚卸は実地数量を一件ずつ記録する。**空の棚（0）は事実である**ので受理する。負の
実地数量は測定ではないので、記録しない。

## 規則

```tei
namespace stock

rule stock.stock_count.counted_quantity_non_negative:
  stock.stock_count.counted_quantity is stock.non_negative
```

<!-- tei: example of stock.stock_count -->
| countedQuantity | stock.stock_count.counted_quantity_non_negative |
| --- | --- |
| 135 | satisfied |
| 0 | satisfied |
| -3 | not-satisfied |
