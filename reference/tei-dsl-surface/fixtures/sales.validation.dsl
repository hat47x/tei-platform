namespace sales

rule sales.order_line.quantity_positive
  attribute sales.order_line.quantity
  is positive

rule sales.order.lines.line_number_unique
  relation sales.order.lines
  attribute sales.order_line.line_number
  is relation-unique

rule sales.order_line.line_number_positive
  attribute sales.order_line.line_number
  is positive
