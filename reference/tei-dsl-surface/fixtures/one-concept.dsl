namespace demo

type Code from std.text values "A" "B"

macro defpair
  params target
  template
    data $target
      attribute id demo.code
      attribute qty std.decimal

defpair Pair

data Line
  attribute line_id std.integer
  relation pair to demo.pair one
    key line_id -> id

operator demo.qty_positive
  takes value: number
implement demo.qty_positive use tei.number.non-negative

rule demo.pair.qty_positive:
  demo.pair.qty is demo.qty_positive
