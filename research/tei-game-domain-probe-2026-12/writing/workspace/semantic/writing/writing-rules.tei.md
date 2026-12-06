# 執筆ワークフローの規則

このWorkspaceの宣言は、執筆ワークフロー（ Cultural Substrate Weaving の受け渡し記録）に
対するものです。ゲーム領域と同じ三つ組（宣言・規則・独立期待値）が、**ジャンルが違う対象でも
成立するか**を確かめるためのものです。

**この定義は執筆の権威ではありません。** SKILL.mdが求める区別を写したものであり、
食い違ったら報告し、執筆側を直す根拠にはしません。

## 断片の順序は、実行の中で重ならない

```tei
namespace writing

operator writing.rule.ordinal_within_range:
  takes value: number
  takes low: number
  takes high: number

rule writing.candidate_fragment.ordinal_within_bounds:
  writing.candidate_fragment.ordinal is writing.rule.ordinal_within_range low: 1 high: 100
```

断片の順序は1以上100以下です。上限は運用の目安であって、この定義が執筆の権威ではありません。

## 作者の決定は、受理か拒否か保留か未解決のいずれかである

値の集合は宣言の型が担保します。実データが集合外の値を持たないことは、probeが報告します。

## 実行の開始時刻は、断片の記録より前である

```text
namespace writing

rule writing.study_run.starts_before_fragments:
  writing.study_run.started_at is not after writing.author_decision.decided_at
```

このブロックは`text`なので定義として読まれません。**暦日を要求する`not-after`は、
ここでは書けません** — 決定時刻と実行開始時刻は暦日だが、この規則が意味するのは
「実行が断片より前に始まってはならない」という**因果**であり、暦日の比較ではないためです。
この限界は研究ノートに記録します。
