namespace stock

data StockItem
  attribute onHand std.integer

data StockGroup
  attribute groupId std.identifier
  relation items to stock.stock_item many

operator stock.at_most_limit
  takes value: number of each row absent as zero
  takes limit: number

implement stock.at_most_limit use stock.at_most_limit

rule stock.stock_item.on_hand_at_most
  stock.stock_item.on_hand is stock.at_most_limit limit: 10 per stock.stock_group.items
