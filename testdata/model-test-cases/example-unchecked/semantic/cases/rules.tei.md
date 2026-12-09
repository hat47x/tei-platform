# 演算子の実装が選ばれていない規則の例表

`cases.amount_band` の宣言はあるが、manifest はこの演算子の実装を選んでいない。
したがって評価器は例表の期待を問えず、`RULE_EXAMPLE_NOT_CHECKED` として返る。

```tei
namespace cases

operator cases.amount_band:
  takes value: number
  takes low: number
  takes high: number

rule cases.order_line.amount_in_band:
  cases.order_line.amount is cases.amount_band low: 0 high: 100
```

<!-- tei: example of cases.order_line -->
| amount | cases.order_line.amount_in_band |
| --- | --- |
| 50 | satisfied |
