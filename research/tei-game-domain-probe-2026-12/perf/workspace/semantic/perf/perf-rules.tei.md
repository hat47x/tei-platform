# パフォーマンス計測の規則

このWorkspaceの宣言は、パフォーマンス計測記録に対するものです。ゲーム領域と同じ三つ組（宣言・規則・独立期待値）が、**ジャンルが違う対象（性能工学）でも成立するか**を確かめるためのものです。

**この定義は性能工学の権威ではありません。** 基準表（`docs/PERFORMANCE_BASELINE.md` §3）が定める予算を写したものであり、食い違ったら報告し、計測側を直す根拠にはしません。

## 計測値は正の数である

```tei
namespace perf

operator perf.rule.value_non_negative:
  takes value: number

rule perf.measurement.p95_non_negative:
  perf.measurement.p95_ms is perf.rule.value_non_negative
```

計測時間は負にならないので、非負の規則が成立します。

## physics tick の p95 は、宣言された予算を超えない

```tei
namespace perf

operator perf.rule.p95_within_budget:
  takes value: number
  takes limit: number

rule perf.measurement.p95_within_tick_budget:
  perf.measurement.p95_ms is perf.rule.p95_within_budget limit: 4
```

**この規則の限界：** 予算は計測種別ごとに異なります（physics tick は4ms、encounter finish のreview は33ms）。1つの規則に1つのlimitしか書けないため、種別ごとに規則を分ける必要があります。**種別ごとの条件付き適用はDSLで書けません**（#2510への既知の不足）。

## encounter finish の p95 は、宣言された予算を超えない

```tei
namespace perf

rule perf.measurement.p95_within_encounter_budget:
  perf.measurement.p95_ms is perf.rule.p95_within_budget limit: 33
```

**この規則の限界（同上）：** physics tick と encounter finish の両方に同じ規則が適用されるため、**種別を見て予算を選ぶ**という操作はDSLで書けません。この限界は研究ノートに記録します。

## 静的メモリは、正の数である

静的メモリ（`static_memory_mb`）には宣言された予算がありません（§3に記載なし）。値の存在だけを確認します。

```tei
namespace perf

rule perf.measurement.value_non_negative_generic:
  perf.measurement.p50_ms is perf.rule.value_non_negative
```
