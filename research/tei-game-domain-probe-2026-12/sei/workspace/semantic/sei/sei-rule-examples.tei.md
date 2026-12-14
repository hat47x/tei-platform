# SEI inquiry記録の規則の例

この文書の表は定義ではありません。**規則が返すと著者が決めた答え**を書きます。
答えは実装を動かして写したものではなく、validatorの規約（空のsummaryは拒否）
と設計の意図から手で決めています。

2行目のsummary欄は**意図的に空欄**です。summaryを持たない記録（値が無い）を
表し、presence規則は `not-satisfied` を返します。

<!-- tei: example of sei.inquiry_record -->
| summary | sei.inquiry_record.summary_present |
| --- | --- |
| "既有のprotocolが4領域を対象にしている" | satisfied |
|  | not-satisfied |
