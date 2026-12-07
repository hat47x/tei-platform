# 送料区分の判定

購入額から送料の区分を決める。`within` が「この決定が答える範囲」を述べているので、
`tei validate` は重複・重なり・抜けをこの表だけで判定できる。

<!-- tei: decision of sales.shipping_band unique within purchase_amount 0 .. -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 500 |
| 10000 ..< 50000 | 300 |
| 50000 .. | 0 |
