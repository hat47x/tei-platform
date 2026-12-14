---
manual: governance-exception-operations
title: 期限付き例外の運用手順
status: current
verified-by: governance-operator
verified-at: 2026-12-09
---

# 期限付き例外の運用手順

規程ガバナンスの意味モデル（`examples/regulation-governance`）と突き合わせるための手順書。
承認・例外・統制はTEIのApplicationではなく、規程ガバナンスの**記録**として扱う。
このため Application は宣言しない。

## 例外の成立確認

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| confirm-valid-to | rule:governance.exception.valid_to_is_stated | - | 終了日が無い例外は成立しない |
| confirm-approver | rule:governance.exception.requester_differs_from_approver | - | 申請者と承認者は別人である |
```

## 例外の被覆と再確認

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| decide-coverage | decision:governance.exception_coverage | - | 期限切れは control-required |
| decide-change | decision:governance.change_reverify | - | 変更種別ごとに再確認する |
```

## 承認と失効

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| approve-exception | approval:governance.exception.approval | - | 承認roleで承認する |
| revoke-exception | exception:governance.exception | - | 失効は理由と日時を残す |
| archive | manual:governance.archive | - | 証跡を保管する |
```

## 誤記と未宣言

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| typo-rule | rule:governance.exception.valid_until | - | 手順書の誤記 |
| typo-decision | decision:governance.exception_covers | - | 手順書の誤記 |
```
