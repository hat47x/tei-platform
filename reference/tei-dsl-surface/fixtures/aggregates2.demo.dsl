namespace sales

data OrderLine
  attribute amount std.integer
  attribute limit std.integer

data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many
  attribute floor std.integer
  attribute ceiling std.integer
  attribute distinctLimit std.integer
  attribute code std.text

operator tei.number.mean_at_most
  takes amount: number of each row absent as zero
  takes limit: number
  refutes on some rows

implement tei.number.mean_at_most use tei.number.mean-at-most

operator tei.number.min_at_least
  takes amount: number of each row
  takes limit: number
  refutes on some rows

implement tei.number.min_at_least use tei.number.min-at-least

operator tei.number.max_at_most
  takes amount: number of each row absent as zero
  takes limit: number
  refutes on some rows

implement tei.number.max_at_most use tei.number.max-at-most

operator tei.any.distinct_at_most
  takes value: any of each row
  takes limit: number
  refutes on some rows

implement tei.any.distinct_at_most use tei.any.distinct-at-most

rule sales.order_line.mean_at_most
  sales.order_line.amount is tei.number.mean_at_most limit: sales.order_line.limit per sales.order.lines

rule sales.order_line.min_at_least
  sales.order_line.amount is tei.number.min_at_least limit: sales.order_line.floor per sales.order.lines

rule sales.order_line.max_at_most
  sales.order_line.amount is tei.number.max_at_most limit: sales.order_line.ceiling per sales.order.lines

rule sales.order_line.distinct_at_most
  sales.order_line.code is tei.any.distinct_at_most limit: sales.order_line.distinct_limit per sales.order.lines
