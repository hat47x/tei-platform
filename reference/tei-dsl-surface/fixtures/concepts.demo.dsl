namespace demo

type Grade from std.text values "A" "B"

data Item
  attribute qty std.decimal required description "quantity"
  attribute cap std.decimal
  attribute budget std.decimal
  attribute code demo.grade

data Order
  attribute order_id std.identifier
  relation items to demo.item many

operator demo.within
  takes value: number
  takes low: number
  takes high: number

implement demo.within use tei.number.within

operator demo.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows

implement demo.every_at_most use tei.number.every-at-most

operator demo.some_above
  takes value: number of each row
  takes limit: number
  confirms on some rows

implement demo.some_above use tei.number.some-above

operator demo.sum_at_most
  takes amount: number of each row
  takes limit: number
  refutes on some rows

implement demo.sum_at_most use tei.number.sum-at-most

rule demo.item.qty_positive
  demo.item.qty is positive

rule demo.item.qty_in_range
  demo.item.qty is demo.within low: 0 high: 100

rule demo.item.qty_at_most
  demo.item.qty is demo.every_at_most limit: demo.item.cap per demo.order.items

rule demo.item.some_above_cap
  demo.item.qty is demo.some_above limit: demo.item.cap per demo.order.items

rule demo.item.sum_at_most
  demo.item.qty is demo.sum_at_most limit: demo.item.budget per demo.order.items
