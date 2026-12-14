# 作者の例表（正しい行と誤った行）

`quantity_positive` は 0 以下を拒否する。1 行目は評価器と一致する期待、2 行目は
わざと評価器と食い違う期待である。本入口はこの食い違いを、生成ケースの検証と
は別枠（`result.examples` と `RULE_EXAMPLE_MISMATCH`）で返す。

<!-- tei: example of cases.order_line -->
| quantity | cases.order_line.quantity_positive |
| --- | --- |
| 1 | satisfied |
| 1 | not-satisfied |
