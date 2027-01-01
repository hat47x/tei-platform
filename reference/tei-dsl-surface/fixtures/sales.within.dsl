namespace sales

data OrderLine
  attribute quantity std.decimal
  attribute lineNumber std.integer

operator sales.within
  takes value: number
  takes low: number
  takes high: number

implement sales.within use tei.number.within

rule sales.order_line.quantity_in_range
  sales.order_line.quantity is sales.within low: 0 high: 100
