# 受注明細の規則

このファイルは、モデル由来テストケース生成の検収に使う規則である。演算子の宣言と規則を
`tei.authoring/v1` のフェンスに書き、値域は規則の側で定数として述べる。

```tei
namespace cases

operator cases.unit_price_within:
  takes value: number
  takes low: number
  takes high: number

operator cases.discount_within:
  takes value: number
  takes low: number
  takes high: number

operator cases.deliver_not_after:
  takes value: date
  takes cutoff: date

operator cases.note_non_empty:
  takes value: text

operator cases.note_holds_value:
  takes value: presence

operator cases.active_is_true:
  takes value: truth

rule cases.order_line.unit_price_in_range:
  cases.order_line.unit_price is cases.unit_price_within low: 0 high: 1000

rule cases.order_line.discount_in_range:
  cases.order_line.discount is cases.discount_within low: 0 high: 100

rule cases.order_line.deliver_by_ordered:
  cases.order_line.deliver_by is cases.deliver_not_after cutoff: cases.order_line.ordered_on

rule cases.order_line.note_not_empty:
  cases.order_line.note is cases.note_non_empty

rule cases.order_line.note_holds_value:
  cases.order_line.note is cases.note_holds_value

rule cases.order_line.active_true:
  cases.order_line.active is cases.active_is_true
```
