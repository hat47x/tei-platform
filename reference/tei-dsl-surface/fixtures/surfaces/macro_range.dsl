namespace sales

macro defrange
  params data op
  template
    data $data
      attribute quantity std.decimal
    operator $op
      takes value number
      takes low number
      takes high number
    rule sales.order_line.quantity_in_range
      sales.order_line.quantity is $op low: 0 high: 100

defrange OrderLine sales.within
