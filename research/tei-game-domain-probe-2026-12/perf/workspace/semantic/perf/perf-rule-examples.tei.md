# パフォーマンス計測の規則の例

この文書の表は定義ではありません。**規則が返すと著者が決めた答え**を書きます。
答えは実装を動かして写したものではなく、`docs/PERFORMANCE_BASELINE.md` §3 の
基準表と設計の意図から手で決めています。

<!-- tei: example of perf.measurement -->
| p95Ms | perf.measurement.p95_non_negative | perf.measurement.p95_within_tick_budget | perf.measurement.p95_within_encounter_budget |
| --- | --- | --- | --- |
| 0.5 | satisfied | satisfied | satisfied |
| 4 | satisfied | satisfied | satisfied |
| 16.7 | satisfied | not-satisfied | satisfied |
| 33 | satisfied | not-satisfied | satisfied |
| 33.1 | satisfied | not-satisfied | not-satisfied |
