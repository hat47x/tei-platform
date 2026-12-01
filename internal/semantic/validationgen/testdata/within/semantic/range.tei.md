# 受注明細の数量範囲

数量の下限はゼロ、上限は明細に指定された数量です。上限を読み取って空だと分かった場合、ゼロとして扱う規則と判定を保留する規則を比較します。

```tei
namespace sales

operator sales.within:
  takes value: number
  takes low: number
  takes high: number absent as zero

rule sales.order_line.quantity_within_limit:
  sales.order_line.quantity is sales.within high: sales.order_line.max_quantity or zero low: 0

rule sales.order_line.quantity_within_limit_strict:
  sales.order_line.quantity is sales.within low: 0 high: sales.order_line.max_quantity
```
