# 単価は負でない

受注明細の単価は0以上である。0は無料の明細として許す。初回手順で追加した
「単価は正」を、この手順で「負でない」へ書き換える。

## 規則

```tei
namespace sales

operator sales.non_negative:
  takes value: number

rule sales.order_line.unit_price_non_negative:
  sales.order_line.unit_price is sales.non_negative
```

`positive`は「0より大きい」なので、単価0の明細を不成立にしていた。0を許すには、
種別の言葉を書き換えるのではなく、**宣言したOperatorと、その実装の選択**で表す。
実装の選択は作業領域の`tei.workspace.yaml`が担い、この手順で1行足す
（`examples/stock-ledger`の`on_hand_non_negative`と同じ形）。

<!-- tei: example of sales.order_line -->
| unitPrice | sales.order_line.unit_price_non_negative |
| --- | --- |
| 100 | satisfied |
| 0 | satisfied |
| -15 | not-satisfied |
