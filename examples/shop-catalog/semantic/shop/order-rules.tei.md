# 注文明細の数量は正である

公開カタログの注文について、明細の数量にまつわる上承りの限界をここに書く。
- **数量は正である。** 0個や負の個数の明細は、注文としては受け付けない。
  1個から始まる。この規則の宣言は `semantic/shop/order.tei` にある
  （`validation shop.order_line.quantity_positive positive`）。

## 例

<!-- tei: example of shop.order_line -->
| quantity | shop.order_line.quantity_positive |
| --- | --- |
| 1 | satisfied |
| 5 | satisfied |
| 0 | not-satisfied |
| -2 | not-satisfied |
|  | undecided |

最後の例の行は、数量が空であるときの答えを束ねる。positive な値が無いときは、
規則は満たされないと決められない（**undecided**）。
`tei validate` はこの行の最後を答えの代わりとして照合する。

### 記録

- `validation ... positive` は「0より大きい」を述べる。0 は満たされない。
- 空の数量は undecided になる。満たされないと決めるには、別の規則
  （required の宣言など）が必要である。
