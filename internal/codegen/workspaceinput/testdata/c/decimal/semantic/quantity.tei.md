# 数量の規則

## 数量は上限以内である

```tei
namespace sales

operator sales.within:
  takes value: number
  takes low: number
  takes high: number

rule sales.order_line.quantity_within_limit:
  sales.order_line.quantity is sales.within low: 0 high: sales.order_line.max_quantity
```

