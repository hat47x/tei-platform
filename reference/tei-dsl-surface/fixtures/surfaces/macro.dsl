namespace sales

macro defline
  params target
  template
    data $target
      attribute quantity std.decimal
      attribute unitPrice std.money

defline OrderLine
