# 規程・例外・承認の規則

期限付き例外が記録として満たすべき形を、TEIの規則として述べる。これらは
**記録そのものの形**と、明示された評価時点における日付の条件を述べる。
判定（適用範囲と例外の覆い）は決定表が述べ、こちらは「期間の終わりがあるか」
「承認の日時があるか」「承認者は申請者と別人か」「評価時点までに承認されたか」を述べる。

## 節の索引

- [規則の宣言](#規則の宣言)
- [期限付き例外は終了日を持つ](#期限付き例外は終了日を持つ)
- [例外は承認日時を持つ](#例外は承認日時を持つ)
- [例外は承認者を持つ](#例外は承認者を持つ)
- [例外の期間は順序を持つ](#例外の期間は順序を持つ)
- [承認は免除の開始より後ではない](#承認は免除の開始より後ではない)
- [承認は評価時点までに成立している](#承認は評価時点までに成立している)
- [失効は承認より前ではない](#失効は承認より前ではない)
- [評価時点は取消日より前である](#評価時点は取消日より前である)
- [例外は申請者を持つ](#例外は申請者を持つ)
- [申請者と承認者は別人である](#申請者と承認者は別人である)
- [例外は承認roleを持つ](#例外は承認roleを持つ)
- [承認roleは統制が要求するroleと一致する](#承認roleは統制が要求するroleと一致する)
- [期間の始まりは評価時点より後に始まらない](#期間の始まりは評価時点より後に始まらない)
- [評価時点は終了日を超えない](#評価時点は終了日を超えない)
- [規程の有効期間は順序を持つ](#規程の有効期間は順序を持つ)

## 規則の宣言

```tei
namespace governance

operator governance.exception.stated:
  takes value: presence

operator governance.exception.people_differ:
  takes value: any
  takes other: any

operator governance.exception.same_role:
  takes value: any
  takes other: any

operator governance.exception.before_day:
  takes value: date
  takes cutoff: date

rule governance.exception.valid_to_is_stated:
  governance.exception.valid_to is governance.exception.stated

rule governance.exception.approved_on_is_stated:
  governance.exception.approved_on is governance.exception.stated

rule governance.exception.approved_by_is_stated:
  governance.exception.approved_by is governance.exception.stated

rule governance.exception.requested_by_is_stated:
  governance.exception.requested_by is governance.exception.stated

rule governance.exception.valid_from_not_after_valid_to:
  governance.exception.valid_from is not after governance.exception.valid_to

rule governance.exception.approved_not_after_valid_from:
  governance.exception.approved_on is not after governance.exception.valid_from

rule governance.exception.approved_not_after_evaluated_on:
  governance.exception.approved_on is not after governance.exception.evaluated_on

rule governance.exception.revocation_not_before_approval:
  governance.exception.approved_on is not after governance.exception.revoked_on if present

rule governance.exception.evaluated_before_revocation:
  governance.exception.evaluated_on is governance.exception.before_day cutoff: governance.exception.revoked_on if present

rule governance.exception.requester_differs_from_approver:
  governance.exception.requested_by is governance.exception.people_differ other: governance.exception.approved_by

rule governance.exception.approver_role_is_stated:
  governance.exception.approver_role is governance.exception.stated

rule governance.exception.approver_role_is_the_required_role:
  governance.exception.approver_role is governance.exception.same_role other: governance.exception.required_role

rule governance.exception.valid_from_not_after_evaluated_on:
  governance.exception.valid_from is not after governance.exception.evaluated_on

rule governance.exception.evaluated_on_not_after_valid_to:
  governance.exception.evaluated_on is not after governance.exception.valid_to

rule governance.regulation.effective_from_not_after_effective_to:
  governance.regulation.effective_from is not after governance.regulation.effective_to if present
```

## 期限付き例外は終了日を持つ

期限のない例外は、いつまでの免除かが分からない。免除の終わりを記録しなければ
ならない。値が無い記録は、この規則では**不成立**である。

<!-- tei: example of governance.exception -->
| validTo | governance.exception.valid_to_is_stated |
| --- | --- |
| 2026-06-30 | satisfied |
| 2026-12-31 | satisfied |
| | not-satisfied |

## 例外は承認日時を持つ

承認された日時が無い例外は、承認の事実を記録していない。

<!-- tei: example of governance.exception -->
| approvedOn | governance.exception.approved_on_is_stated |
| --- | --- |
| 2026-03-15 | satisfied |
| | not-satisfied |

## 例外は承認者を持つ

承認者が空の例外は、誰の判断で免除したかを記録していない。

<!-- tei: example of governance.exception -->
| approvedBy | governance.exception.approved_by_is_stated |
| --- | --- |
| "suzuki" | satisfied |
| | not-satisfied |

## 例外の期間は順序を持つ

免除の開始は終了より後にならない。両方の値がそろって初めて述べる。

<!-- tei: example of governance.exception -->
| validFrom | validTo | governance.exception.valid_from_not_after_valid_to |
| --- | --- | --- |
| 2026-04-01 | 2026-06-30 | satisfied |
| 2026-04-01 | 2026-04-01 | satisfied |
| 2026-07-01 | 2026-06-30 | not-satisfied |
| 2026-04-01 |  | undecided |

最後の行は終了日が空である。終了日の無い例外を「期間の順序」で判定することは
できない。**期限付き例外であることは、この規則ではなく
`valid_to_is_stated` が縛る。**

## 承認は免除の開始より後ではない

免除を始める前に承認が要る。承認の日時が免除の開始より後なら、その例外は
開始時点で承認されていなかった。

<!-- tei: example of governance.exception -->
| approvedOn | validFrom | governance.exception.approved_not_after_valid_from |
| --- | --- | --- |
| 2026-03-15 | 2026-04-01 | satisfied |
| 2026-04-01 | 2026-04-01 | satisfied |
| 2026-04-02 | 2026-04-01 | not-satisfied |
|  | 2026-04-01 | undecided |

## 承認は評価時点までに成立している

承認日当日から承認の事実を評価に使える。未来の承認を現在の承認として扱わない。
評価時点または承認日の値が読めなければ、この日付規則の答えは `undecided` である。
承認日の取得済み空値は、別のpresence規則が不成立とする。

<!-- tei: example of governance.exception -->
| approvedOn | evaluatedOn | governance.exception.approved_not_after_evaluated_on |
| --- | --- | --- |
| 2026-04-01 | 2026-04-02 | satisfied |
| 2026-04-01 | 2026-04-01 | satisfied |
| 2026-04-02 | 2026-04-01 | not-satisfied |
| 2026-04-01 |  | undecided |
|  | 2026-04-01 | undecided |

## 失効は承認より前ではない

承認されていない例外を失効させることはできない。取り消しの日時がある記録に
ついてだけ述べる（`if present`）。取り消されていない例外は、この規則の対象外で
ある。

<!-- tei: example of governance.exception -->
| approvedOn | revokedOn | governance.exception.revocation_not_before_approval |
| --- | --- | --- |
| 2026-03-15 | 2026-05-01 | satisfied |
| 2026-03-15 | 2026-03-15 | satisfied |
| 2026-03-15 | 2026-03-01 | not-satisfied |
| 2026-03-15 |  | satisfied |

## 評価時点は取消日より前である

取消日当日から承認は無効となる。取消日がないことを確認できた場合は、
この規則は成立する。取消日が未取得なら判定不能であり、未取消とはみなさない。
この規則単体の成立は、他の承認条件や期間の成立を保証しない。

<!-- tei: example of governance.exception -->
| evaluatedOn | revokedOn | governance.exception.evaluated_before_revocation |
| --- | --- | --- |
| 2026-10-31 | 2026-11-01 | satisfied |
| 2026-11-01 | 2026-11-01 | not-satisfied |
| 2026-11-02 | 2026-11-01 | not-satisfied |
| 2026-11-01 |  | satisfied |
| 2026-11-01 | not-fetched | undecided |
| not-fetched | 2026-11-01 | undecided |

## 例外は申請者を持つ

申請者が記録されていない場合、職務分掌を満たす承認として扱わない。
取得済みで値がない場合は不成立、未取得の場合は判定不能である。

<!-- tei: example of governance.exception -->
| requestedBy | governance.exception.requested_by_is_stated |
| --- | --- |
| "sato" | satisfied |
| | not-satisfied |
| not-fetched | undecided |

## 申請者と承認者は別人である

例外の免除を申請した者と、それを承認した者は別人でなければならない
（職務分掌）。同じ者が両方を務めた記録は不成立である。

<!-- tei: example of governance.exception -->
| requestedBy | approvedBy | governance.exception.requester_differs_from_approver |
| --- | --- | --- |
| "sato" | "suzuki" | satisfied |
| "suzuki" | "sato" | satisfied |
| "suzuki" | "suzuki" | not-satisfied |
|  | "suzuki" | undecided |

## 例外は承認roleを持つ

承認したときの役割が記録されていない例外は、統制が求める承認として扱わない。

<!-- tei: example of governance.exception -->
| approverRole | governance.exception.approver_role_is_stated |
| --- | --- |
| "sales-manager" | satisfied |
| | not-satisfied |
| not-fetched | undecided |

## 承認roleは統制が要求するroleと一致する

要求するroleは、条項に結び付く統制から読む。例外の側に書き写さない。統制の候補が
無いときや、読んでいないときは判定不能であり、一致したとはみなさない。
これは記録された承認の役割についての規則であり、いまの操作の認可ではない。

<!-- tei: example of governance.exception -->
| approverRole | requiredRole | governance.exception.approver_role_is_the_required_role |
| --- | --- | --- |
| "sales-manager" | "sales-manager" | satisfied |
| "sales-clerk" | "sales-manager" | not-satisfied |
| "sales-manager" |  | undecided |
| "sales-manager" | not-fetched | undecided |

## 期間の始まりは評価時点より後に始まらない

例外の開始日は、評価時点を超えて未来に始まらない。評価時点が無い記録は、
この規則の答えを決められない（`undecided`）。未取得を false に丸めない。

<!-- tei: example of governance.exception -->
| validFrom | evaluatedOn | governance.exception.valid_from_not_after_evaluated_on |
| --- | --- | --- |
| 2026-04-01 | 2026-05-01 | satisfied |
| 2026-04-01 | 2026-04-01 | satisfied |
| 2026-05-02 | 2026-05-01 | not-satisfied |
| 2026-04-01 |  | undecided |

## 評価時点は終了日を超えない

評価時点が例外の終了日を超えていれば、時点は期間の外である。評価時点が無い
記録は undecided（未取得を期間外に丸めない）。当日は両端に含める。

<!-- tei: example of governance.exception -->
| evaluatedOn | validTo | governance.exception.evaluated_on_not_after_valid_to |
| --- | --- | --- |
| 2026-05-01 | 2026-06-30 | satisfied |
| 2026-06-30 | 2026-06-30 | satisfied |
| 2026-07-01 | 2026-06-30 | not-satisfied |
|  | 2026-06-30 | undecided |

## 規程の有効期間は順序を持つ

規程の開始は終了より後にならない。終了日の無い規程は、この規則の対象外では
なく「続いている」ものである（`if present`）。

<!-- tei: example of governance.regulation -->
| effectiveFrom | effectiveTo | governance.regulation.effective_from_not_after_effective_to |
| --- | --- | --- |
| 2026-04-01 | 2027-03-31 | satisfied |
| 2026-04-01 | 2026-04-01 | satisfied |
| 2026-04-01 | 2026-03-31 | not-satisfied |
| 2026-04-01 |  | satisfied |
