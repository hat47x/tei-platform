# 保留した出荷には理由を書く

出荷を保留するとき、顧客には理由を伝える。保留した日を記録したのに理由の文が
無い出荷は、顧客に何も説明できない。この規則は**値の有無**を述べるものであって、
理由の文が妥当かどうかは述べない。

引き金は真偽値ではなく**日付の有無**である。`heldOn` に値がある出荷だけが
「保留した出荷」であり、値が無い出荷は保留していない。`false` という真偽値は
「値がある」ので、真偽値を引き金にすると「保留していない」出荷にも理由を要求して
しまう——この例が真偽値ではなく日付を使う理由である。

## 規則

```tei
namespace dispatch

rule dispatch.shipment.hold_reason_required:
  dispatch.shipment.hold_reason is required if dispatch.shipment.held_on
```

<!-- tei: example of dispatch.shipment -->
| heldOn | holdReason | dispatch.shipment.hold_reason_required |
| --- | --- | --- |
| 2026-04-02 | "customs inspection" | satisfied |
| 2026-04-02 |  | not-satisfied |
|  |  | satisfied |
|  | "wrong address" | satisfied |
