---
manual: order-report-operations
title: 帳票の発行・再発行・訂正の運用手順
application: order_entry
status: current
verified-by: report-operator
verified-at: 2026-12-09
---

# 帳票の発行・再発行・訂正の運用手順

`testdata/template-fill` の Workspace が宣言する帳票パターン（`print-template order-lines`）と、
発行・再発行・訂正の運用手順を突き合わせるための手順書。

## 受注一覧帳票

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| issue-lines | report-issue:order_entry.lines | - | 受注一覧を発行する |
| reissue-lines | report-reissue:order_entry.lines | - | 再発行は発行番号を控える |
```

## 受注一件の帳票

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| issue-record | report-issue:order_entry.record | - | 一件の控えを発行する |
| correct-record | report-correct:order_entry.record | - | 訂正後は新しい発行番号で出す |
```

## 未宣言の媒体と誤記

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| issue-plain | report-issue:order_entry.plain | - | このパターンはprint-templateを宣言していない |
| typo-report | report-issue:order_entry.lines_v2 | - | 手順書の誤記 |
```
