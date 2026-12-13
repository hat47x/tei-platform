namespace sales

data OrderLine
  attribute quantity std.integer
  attribute limit std.integer
  attribute note std.text
  attribute pairKey std.text
  attribute pairValue std.text

data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many

operator tei.number.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows

implement tei.number.every_at_most use tei.number.every-at-most

operator tei.any.every_same_as
  takes value: any of each row
  takes other: any of each row
  refutes on some rows

implement tei.any.every_same_as use tei.any.every-same-as

operator tei.any.some_same_as
  takes value: any of each row
  takes other: any of each row
  confirms on some rows

implement tei.any.some_same_as use tei.any.some-same-as

operator tei.text.every_non_empty
  takes value: text of each row
  refutes on some rows

implement tei.text.every_non_empty use tei.text.every-non-empty

rule sales.order_line.quantities_at_most
  sales.order_line.quantity is tei.number.every_at_most limit: sales.order_line.limit per sales.order.lines

rule sales.order_line.keys_same
  sales.order_line.pair_key is tei.any.every_same_as other: sales.order_line.pair_value per sales.order.lines

rule sales.order_line.keys_some_same
  sales.order_line.pair_key is tei.any.some_same_as other: sales.order_line.pair_value per sales.order.lines

rule sales.order_line.notes_non_empty
  sales.order_line.note is tei.text.every_non_empty per sales.order.lines
