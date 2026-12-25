# 誤った期待の例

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
| 1 | 3 | not-satisfied |
