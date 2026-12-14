# 決定表が読む入力の宣言

決定表は「宣言した入力から、どの答えを返すか」を述べる。入力の値（規程が
期間内か、例外が承認済みか等）は、読者が読んだ記録から渡す。ここでは型だけを
定める。

```tei
namespace governance

operator governance.regulation_applies:
  takes subject_kind_matches: truth
  takes org_unit_matches: truth
  takes regulation_in_period: truth

operator governance.exception_coverage:
  takes exception_granted: truth
  takes exception_in_period: truth
  takes exception_scope_matches: truth

operator governance.change_reverify:
  takes change_kind: text
```
