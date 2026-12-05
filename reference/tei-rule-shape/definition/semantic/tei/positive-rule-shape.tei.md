# 正値判定の規則が満たすべき形

正値判定（positive）の規則の定義は、次の三つを満たします。

- 規則IDがある。
- 対象項目（所属Dataの属性ID）がある。
- 対象関係（Relation）を指定しない。

この文書は、その三つの条件をTEIの規則として書いたものです。
判定には、TEIが出荷している存在判定（値があるか・ないか）をそのまま使います。
値を読めなかった項目は「値がない」とは扱わず、判定を保留します。

ここで扱うのは正値判定の規則だけです。規則の種類による振り分け、
Goの名前としての妥当性、withinの束縛、「0より大きい」という演算の意味は扱いません。

<!-- tei: data PositiveValidation in tei -->
| attribute | type | required | display | description |
| --- | --- | --- | --- | --- |
| ruleId | std.identifier | no | 規則ID | 規則の識別子。必要かどうかは下の規則で定める |
| attributeId | std.identifier | no | 対象項目 | 評価対象の属性ID。必要かどうかは下の規則で定める |
| relationId | std.identifier | no | 対象関係 | 指定してはならないことを下の規則で定める |

```tei
namespace tei

operator tei.rule_shape.stated:
  takes value: presence

operator tei.rule_shape.not_stated:
  takes value: presence

rule tei.positive_validation.rule_id_is_stated:
  tei.positive_validation.rule_id is tei.rule_shape.stated

rule tei.positive_validation.attribute_id_is_stated:
  tei.positive_validation.attribute_id is tei.rule_shape.stated

rule tei.positive_validation.relation_id_is_not_stated:
  tei.positive_validation.relation_id is tei.rule_shape.not_stated
```

<!-- tei: cases of tei.rule_shape.stated -->
| value | expect |
| --- | --- |
| present | satisfied |
| absent | not-satisfied |

<!-- tei: cases of tei.rule_shape.not_stated -->
| value | expect |
| --- | --- |
| present | not-satisfied |
| absent | satisfied |
