namespace sales

data OrderLine
  attribute quantity std.integer
  attribute limit std.integer

data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many

operator sales.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows

implement sales.every_at_most use tei.number.every-at-most

rule sales.order_line.quantities_bounded
  sales.order_line.quantity is sales.every_at_most limit: sales.order_line.limit per sales.order.lines
