---
manual: order-recovery-operations
title: 失敗時と復旧の運用手順
application: order_entry
status: current
verified-by: ops-operator
verified-at: 2026-12-09
---

# 失敗時と復旧の運用手順

effect を持つ操作の失敗時の把握と、どの記録種別を読んで復旧を決めるかを、
`operations-timeline` の記録種別（run-log・effect-journal・access-journal・issue-log・operation-log）と対応付ける。

## 失敗の把握

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| fail-create | fail:order_entry.create.sales.order | - | 受注作成は失敗しうる |
| fail-update | fail:order_entry.update.sales.order | - | 受注更新は失敗しうる |
| fail-line-create | fail:order_entry.create.sales.order_line | - | 明細作成は失敗しうる |
```

## 復旧

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| recover-create | recover:run-log:order_entry.create.sales.order | - | run-log で最後の試行を読む |
| recover-update | recover:effect-journal:order_entry.update.sales.order | - | effect-journal で副作用を確認する |
| recover-line-create | recover:operation-log:order_entry.create.sales.order_line | - | operation-log で業務結果を読む |
| orphan-recover | recover:access-journal:order_entry.read.sales.order | - | read には fail step が無い（片側だけ） |
```

## 誤り

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| bad-kind | recover:not-a-log:order_entry.update.sales.order | - | 記録種別の誤記 |
| bad-fail | fail:order_entry.submit.sales | - | 操作IDの誤記 |
```
