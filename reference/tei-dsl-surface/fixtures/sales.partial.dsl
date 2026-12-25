namespace sales

data OrderLine
  attribute quantity std.decimal

operator sales.within
  takes value: number
  takes low: number
  takes high: number
  refutes on some rows

implement sales.within use tei.number.within

rule sales.order_line.quantity_positive
  sales.order_line.quantity is positive

rule sales.order_line.quantity_in_range
  sales.order_line.quantity is sales.within low: 0 high: 100
