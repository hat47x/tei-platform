# SEI inquiry記録の規則

このWorkspaceの宣言は、SEIのinquiry記録（問い・出典・出典を引用する記録）に対するものです。ゲーム・執筆・性能計測と同じ三つ組（宣言・規則・独立期待値）が、**出典を引用する証拠連鎖の記録形**でも成立するかを確かめるためのものです。

**この定義はSEI運用の権威ではありません。** プロデューサのvalidator（`dogfood_core.py`）が定める集合と必須項目を写したものであり、食い違ったら報告し、SEI側を直す根拠にはしません。

## 記録には、要約がある

```tei
namespace sei

operator sei.rule.summary_present:
  takes value: presence

rule sei.inquiry_record.summary_present:
  sei.inquiry_record.summary is sei.rule.summary_present
```

validatorは空のsummaryを拒否します。宣言の`required`と、このpresence規則が同じ事実を二重に確かめます。

## 記録の種別は、宣言された5値のどれかである

種別の集合（`observation`・`unknown`・`conflict`・`hypothesis`・`recommendation`）は、本番コードの定数`RECORD_KINDS`から写します。集合の外の値は**validatorが拒否する閉じた集合**なので、probeは集合外を`Finding`として報告します（[開いた集合の規約](../../../../../tei-cross-domain-probe-2026-11/OPEN_SET_POLICY.md)の選択肢A判断が適用される集合です）。

## この記録形で書けないこと

| 問い | 限界 | 帰属 |
| --- | --- | --- |
| `unknown`／`conflict`の記録は`status`（`open`／`resolved`）を持つべき | **種別ごとの条件付き必須**は書けない。`required-if`は属性の有無を条件にできても、`kind`の列挙値の一致を条件にできない | [#2510](https://github.com/hat47x/tei-platform/issues/2510) |
| `observation`／`hypothesis`の記録は`source_refs`を最低1つ持つべき | **関係に「最低1行」のcardinalityが無い**。「無い」も「最低1つ」も書けない。引用の欠如はprobeが`Finding`で報告する | [#2510](https://github.com/hat47x/tei-platform/issues/2510) |
| `source_refs`が名指す出典が宣言されていること | 関係の参照整合は宣言で表せず、probeが`Finding`で報告する（ゲーム領域の列挙照合と同じ扱い） | [#2510](https://github.com/hat47x/tei-platform/issues/2510) |
| 記録の`captured_at`が問いの`created_at`以後である | 記録間の時刻順序は書けない（`not-after`は暦日を要求し、同一記録内の比較は別問題） | [#4193](https://github.com/hat47x/tei-platform/issues/4193) |

**この記録形の面白さは、書ける規則が1本しかないことにあります。** 出典を引用する証拠連鎖の本質的な検査（引用の存在・整合・種別ごとの条件）は、どれも既存語彙の外です。三つ組の「宣言・規則・独立期待値」は成立しますが、規則が担う割合は小さく、検査の多くはprobe側の`Finding`になります。