# 執筆ワークフローの規則

このWorkspaceの宣言は、執筆ワークフロー（ Cultural Substrate Weaving の受け渡し記録）に
対するものです。ゲーム領域と同じ三つ組（宣言・規則・独立期待値）が、**ジャンルが違う対象でも
成立するか**を確かめるためのものです。

**この定義は執筆の権威ではありません。** SKILL.mdが求める区別を写したものであり、
食い違ったら報告し、執筆側を直す根拠にはしません。

## 断片の順序は、運用が定める区間の中にある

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
**この規則が見るのは区間だけです。** 順序が実行の中で重ならないこと（一意性）は、
別の規則（`relation-unique`）で書く別の問いであり、ここでは扱いません。

## 作者の決定は、受理か拒否か保留か未解決のいずれかである

値の集合は宣言の型が担保します。実データが集合外の値を持たないことは、probeが報告します。

## 実行の開始時刻は、断片の決定時刻より後であるべきではない

```text
namespace writing

rule writing.study_run.starts_before_fragments:
  writing.study_run.started_at is not after writing.author_decision.decided_at
```

このブロックは`text`なので定義として読まれません。**暦日を要求する`not-after`は、
ここでは書けません。** また、この仮の規則名と本文は**逆の意味**になっていました:
`started_at is not after decided_at` は「開始は決定より後ではない（＝決定より前か同時）」
を読むので、実行が断片の決定より**前に始まってよい**ことになります。運用として意味があるのは
「決定は実行より後に行われる」という**因果の順序**であり、暦日の前後比較だけでは書けません。
この限界は研究ノートに記録します。
