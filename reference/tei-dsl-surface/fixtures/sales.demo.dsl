namespace sales

data OrderLine
  attribute lineNumber type std.integer
  attribute quantity type std.decimal
  attribute unitPrice type std.money

data Order
  attribute orderId type std.identifier
  relation lines to sales.order_line many

operator sales.non_negative
  takes value number

implement sales.non_negative use tei.number.non-negative

rule sales.order_line.quantity_positive
  attribute sales.order_line.quantity
  is positive

rule sales.order.lines.line_number_unique
  relation sales.order.lines
  attribute sales.order_line.line_number
  is relation-unique

rule sales.order_line.unit_price_non_negative
  attribute sales.order_line.unit_price
  is sales.non_negative
