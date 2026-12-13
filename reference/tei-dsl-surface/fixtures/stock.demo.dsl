namespace stock

data StockItem
  attribute onHand std.integer
  attribute limit std.integer

operator stock.at_most_limit
  takes value: number of each row absent as zero
  takes limit: number

implement stock.at_most_limit use stock.at_most_limit

rule stock.stock_item.on_hand_at_most
  stock.stock_item.on_hand is stock.at_most_limit limit: stock.stock_item.limit
