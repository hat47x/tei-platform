# 入出庫日の規則

## 移動日は計上日より後ではない

```tei
namespace stock

rule stock.movement.moved_on_not_after_counted_on:
	stock.movement.moved_on is not after stock.movement.counted_on
```

