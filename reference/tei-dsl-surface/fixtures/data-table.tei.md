# 受注明細のData表

<!-- tei: data OrderLine in sales -->
| attribute | type | required |
| --- | --- | --- |
| lineNumber | std.integer | yes |
| quantity | std.integer | yes |

```tei
namespace sales

rule sales.order_line.line_number_positive:
  sales.order_line.line_number is positive
```
