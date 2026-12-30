namespace demo

data Item
  attribute shipped std.date
  attribute deadline std.date
  attribute cutoff std.date

data Line
  attribute line_no std.integer
  attribute shipped std.date
  attribute deadline std.date
  attribute cutoff std.date

data Order
  attribute order_id std.integer
  relation lines to demo.line many

operator demo.not_before
  takes value: date
  takes deadline: date

implement demo.not_before use tei.day.not-before

operator demo.not_after
  takes value: date
  takes cutoff: date

implement demo.not_after use tei.day.not-after

operator demo.every_not_before
  takes value: date of each row
  takes deadline: date
  refutes on some rows

implement demo.every_not_before use tei.day.every-not-before

operator demo.every_not_after
  takes value: date of each row
  takes cutoff: date
  refutes on some rows

implement demo.every_not_after use tei.day.every-not-after

operator demo.some_before
  takes value: date of each row
  takes deadline: date
  confirms on some rows

implement demo.some_before use tei.day.some-before

rule demo.item.shipped_not_before
  demo.item.shipped is demo.not_before deadline: demo.item.deadline

rule demo.item.shipped_not_after
  demo.item.shipped is demo.not_after cutoff: demo.item.cutoff

rule demo.line.shipped_not_before
  demo.line.shipped is demo.every_not_before deadline: demo.line.deadline per demo.order.lines

rule demo.line.shipped_not_after
  demo.line.shipped is demo.every_not_after cutoff: demo.line.cutoff per demo.order.lines

rule demo.line.some_shipped_before
  demo.line.shipped is demo.some_before deadline: demo.line.deadline per demo.order.lines
