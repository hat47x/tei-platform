---
manual: order-entry-operations
title: 受注受付の運用手順
application: order_entry
status: current
verified-by: store-operator
verified-at: 2026-12-01
---

# 受注受付の運用手順

受注の受付から取消までの、日次で行う操作をまとめる。この文書は運用の知識資産であり、TEIの意味の正本ではない。

## 受注の受付

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| receive | operation:order_entry.create.sales.order | ok | 締め前の受付に限る |
| cancel | operation:order_entry.update.sales.order | ok | 締め後の取消は理由を残す |
```

## 受注の照会

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| read-order | operation:order_entry.read.sales.order | ok | 受注番号で一件を開く |
| list-orders | operation:order_entry.list.sales.order | ok | - |
| browse-orders | query:order_entry.recent_orders | - | 直近の受注を一覧で確認する |
| check-quantity | rule:sales.order_line.quantity_positive | - | - |
```

直近の受注は `order_entry.recent_orders` を照会する。

## 取消と帳票

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| cancel-after-close | operation:order_entry.update.sales.order | outcome:completed | 締め後は理由必須 |
| print-slip | manual:print-order-slip | - | 控えを印刷して保管する |
| submit-order | operation:order_entry.submit.sales.order | ok | 送信は現行画面では未実装 |
| typo-rule | rule:sales.order_line.line_nuber_positive | - | 手順書の誤記 |
| typo-query | query:order_entry.recent_order | - | 手順書の誤記 |
```

取消は `sales.order.cancel` を経由する（未設計）。
