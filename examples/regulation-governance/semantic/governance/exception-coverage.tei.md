# 期限付き例外が義務を覆うか

ある条項が適用されるとき、その義務は「承認された例外が、期間内にあり、
対象範囲も一致する」場合にだけ免除される。三つのうち一つでも欠ければ、
義務はそのまま残る。

| 承認 | 期間 | 範囲 | 答え |
| --- | --- | --- | --- |
| ある | 期間内 | 一致する | 例外が覆う |
| ある | 期間内 | 一致しない | 義務が残る |
| ある | 期間外 | 一致する | 義務が残る |
| ある | 期間外 | 一致しない | 義務が残る |
| ない | 期間内 | 一致する | 義務が残る |
| ない | 期間内 | 一致しない | 義務が残る |
| ない | 期間外 | 一致する | 義務が残る |
| ない | 期間外 | 一致しない | 義務が残る |

**期限を過ぎた例外は免除しない。** 期間外の行（三行目）が「義務が残る」で
あることが、この表の要点である。承認が取り消された場合も同じく「承認なし」
として扱い、免除しない。「わからない」はこの表に書かない。三つの事実のどれかが
読めないときは、表を当てずに判定不能として返す。

承認と期間の事実は、下の表の `derives` が名指す規則から導く。`tei decide -record` の記録も、
`tei view -environment` が実DBから読んだ行も、同じ規則で判定する。SQLは元の値だけを返す。

導出は、申請者と承認者の存在、職務分掌、承認roleが統制の要求roleと一致することを検査する。
そのうえで、承認が免除開始日および評価時点より後でないことと、取消日が
承認日より前ではないこと、評価時点が取消日より厳密に前であることを検査する。
取消日が取得済みで空なら取消日に関する二つの規則は成立し、未取得なら判定不能となる。
期間の事実は開始日と終了日の二つの比較の論理積である。片方が欠損・未取得でも、
他方で期間外が確定すれば不成立となる。反例がなく片方が不明なら判定不能であり、
期限のない例外を無期限の免除とは扱わない。これは期間の事実の評価であって、
別の事実が未決の決定表に回答を強制するものではない。
これは記録された事実の判定であり、いまの操作の認可や、承認そのものの真正性は確かめない。
実DB経路では、条項に結び付く統制候補が0件でも例外記録を消さない。
要求roleを確認できない場合、他の承認条件で不成立が確定しない限り承認事実は判定不能となる。
複数の統制候補によって同一例外の行が重複する場合は既存の読取境界が拒否する。
見えている候補が一件でも、行レベル保護で別の候補が隠れうる間は、要求roleを確認できない場合として扱う。
これは対象統制を選ぶ規則ではなく、個別統制か集合かという業務上の意味は未決である。

<!-- tei: decision of governance.exception_coverage unique answers text derives exception_granted from governance.exception.approved_on_is_stated governance.exception.approved_by_is_stated governance.exception.requested_by_is_stated governance.exception.requester_differs_from_approver governance.exception.approver_role_is_stated governance.exception.approver_role_is_the_required_role governance.exception.approved_not_after_valid_from governance.exception.approved_not_after_evaluated_on governance.exception.revocation_not_before_approval governance.exception.evaluated_before_revocation derives exception_in_period from governance.exception.valid_from_not_after_evaluated_on governance.exception.evaluated_on_not_after_valid_to -->
| exception_granted | exception_in_period | exception_scope_matches | answer |
| --- | --- | --- | --- |
| true | true | true | "exception-covers" |
| true | true | false | "control-required" |
| true | false | true | "control-required" |
| true | false | false | "control-required" |
| false | true | true | "control-required" |
| false | true | false | "control-required" |
| false | false | true | "control-required" |
| false | false | false | "control-required" |
