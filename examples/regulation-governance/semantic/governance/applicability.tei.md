# 規程の適用範囲の判定

一つの条項について、対象種別・組織・規程の有効期間の三つがすべて一致した
ときだけ「適用する」と答える。一つでも一致しなければ適用しない。

| 対象種別 | 組織 | 規程の期間 | 答え |
| --- | --- | --- | --- |
| 一致する | 一致する | 期間内 | 適用する |
| 一致する | 一致する | 期間外 | 適用しない |
| 一致する | 一致しない | 期間内 | 適用しない |
| 一致する | 一致しない | 期間外 | 適用しない |
| 一致しない | 一致する | 期間内 | 適用しない |
| 一致しない | 一致する | 期間外 | 適用しない |
| 一致しない | 一致しない | 期間内 | 適用しない |
| 一致しない | 一致しない | 期間外 | 適用しない |

**この判定は事実の組み合わせだけを読む。** 対象がどの条項に結ばれているかは
`governance.binding` の宣言が述べ、期間の内外は読者が日付から読む。決定表は
その事実を判断に写すだけで、対象一覧を自分で作らない。

<!-- tei: decision of governance.regulation_applies unique answers text -->
| subject_kind_matches | org_unit_matches | regulation_in_period | answer |
| --- | --- | --- | --- |
| true | true | true | "applies" |
| true | true | false | "not-applies" |
| true | false | true | "not-applies" |
| true | false | false | "not-applies" |
| false | true | true | "not-applies" |
| false | true | false | "not-applies" |
| false | false | true | "not-applies" |
| false | false | false | "not-applies" |
