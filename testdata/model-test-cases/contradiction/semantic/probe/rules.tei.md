# 矛盾する二つの範囲

このファイルは、モデル自身が矛盾する値域を述べたときに、生成器がその矛盾を
`DECLARED_CONSTRAINTS_CONFLICT` として返し、生成した期待を「照合済み」と数えない
ことを確かめるための fixture である。

```tei
namespace probe

operator probe.band_low:
  takes value: number
  takes low: number
  takes high: number

operator probe.band_high:
  takes value: number
  takes low: number
  takes high: number

rule probe.order_line.amount_low:
  probe.order_line.amount is probe.band_low low: 10 high: 20

rule probe.order_line.amount_high:
  probe.order_line.amount is probe.band_high low: 30 high: 40
```
