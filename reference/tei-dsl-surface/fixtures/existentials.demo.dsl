namespace demo

data Line
  attribute qty std.decimal
  attribute cap std.decimal

data Order
  attribute order_id std.identifier
  relation lines to demo.line many

operator demo.some_above
  takes value: number of each row
  takes limit: number
  confirms on some rows

implement demo.some_above use tei.number.some-above

operator demo.some_below
  takes value: number of each row
  takes floor: number
  confirms on some rows

implement demo.some_below use tei.number.some-below

operator demo.some_outside
  takes value: number of each row
  takes low: number
  takes high: number
  confirms on some rows

implement demo.some_outside use tei.number.some-outside

rule demo.line.any_above
  demo.line.qty is demo.some_above limit: demo.line.cap per demo.order.lines

rule demo.line.any_below
  demo.line.qty is demo.some_below floor: 5 per demo.order.lines

rule demo.line.any_outside
  demo.line.qty is demo.some_outside low: 1 high: demo.line.cap per demo.order.lines
