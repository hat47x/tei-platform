namespace sales

data OrderLine
  attribute orderId std.identifier
  attribute amount std.integer
  attribute limit std.integer

operator tei.number.sum_at_most
  takes amount: number of each row absent as zero
  takes limit: number
  refutes on some rows

implement tei.number.sum_at_most use tei.number.sum_at_most

operator tei.number.count_at_most
  takes value: presence of each row
  takes limit: number
  refutes on some rows

implement tei.number.count_at_most use tei.number.count_at_most

rule sales.order_line.total_at_most
  sales.order_line.amount is tei.number.sum_at_most limit: sales.order_line.limit for each sales.order_line.order_id

rule sales.order_line.count_at_most
  sales.order_line.amount is tei.number.count_at_most limit: sales.order_line.limit for each sales.order_line.order_id
