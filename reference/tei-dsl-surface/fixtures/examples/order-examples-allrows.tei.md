# 全行に対する期待

```tei
namespace sales

data OrderLine
  attribute lineNumber std.integer
  attribute quantity std.integer

rule sales.order_line.quantity_positive
  sales.order_line.quantity is positive
```

<!-- tei: example of sales.order_line expecting sales.order_line.quantity_positive not-satisfied -->
| lineNumber | quantity |
| --- | --- |
| 1 | 3 |
| 2 | 0 |
