# Demo — one Markdown home page

```tei
namespace demo

type Grade from std.text values "A" "B"

macro defline
  params target
  template
    data $target
      attribute qty std.decimal
      attribute cap std.decimal

defline Extra

data Item
  attribute code demo.grade
  attribute qty std.decimal required description "quantity"
  attribute cap std.decimal

data Order
  attribute order_id std.identifier
  relation items to demo.item many

operator demo.at_most
  takes value: number
  takes limit: number

implement demo.at_most use tei.number.at-most

rule demo.item.qty_at_most
  demo.item.qty is demo.at_most limit: demo.item.cap per demo.order.items
```

<!-- tei: example of demo.item -->
| qty | cap | demo.item.qty_at_most |
| --- | --- | --- |
| 3 | 8 | satisfied |
| 5 | 8 | satisfied |
