namespace sales

operator sales.within:
  takes value: number
  takes low: number
  takes high: number
  refutes on some rows

operator sales.non_negative:
  takes value: number

rule sales.order_line.quantity_in_range:
  sales.order_line.quantity is sales.within low: 0 high: 100

rule sales.order_line.quantity_positive:
  sales.order_line.quantity is positive

rule sales.order.lines.line_number_unique:
  sales.order_line.line_number is unique per sales.order.lines
