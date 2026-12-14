# 評価器と一致する例表（一つの文書に二つの表）

`quantity_positive` は 0 以下を拒否する。どちらの表の期待も評価器の答えと
一致する。本入口は表の数と文書の数を別々に数える（`tables:2`・`files:1`）。

<!-- tei: example of cases.order_line -->
| quantity | cases.order_line.quantity_positive |
| --- | --- |
| 1 | satisfied |
| 0 | not-satisfied |

<!-- tei: example of cases.order_line -->
| quantity | cases.order_line.quantity_positive |
| --- | --- |
| 5 | satisfied |
| -2 | not-satisfied |
