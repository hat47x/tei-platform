# 受注明細の例

```tei
namespace sales

data OrderLine
  attribute lineNumber std.integer
  attribute quantity std.integer

rule sales.order_line.quantity_positive
  sales.order_line.quantity is positive
```

<!-- tei: example of sales.order_line -->
| lineNumber | quantity | sales.order_line.quantity_positive |
| --- | --- | --- |
| 1 | 3 | satisfied |
| 2 | 0 | not-satisfied |
| 3 | | undecided |
