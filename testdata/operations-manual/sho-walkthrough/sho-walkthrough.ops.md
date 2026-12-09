---
manual: sho-authoring-walkthrough
title: SHO で設計情報から文書を作り、直す — 一続きの手順
status: current
verified-by: sho-runbook-test
verified-at: 2026-12-05
---

# SHO で設計情報から文書を作り、直す — 一続きの手順

SHO の手順書を TEI の `operations-manual` で読むための写し。元の手順書は
SHO リポジトリの `docs/sho-authoring-walkthrough-2026-12.md` で、同リポジトリの
`test/runbook.test.cjs` が手順を実行して主張を検証している。
ここでは、TEI が宣言しない操作（SHO の CLI・画面・表示）を記録し、
未設計アクションとして発掘されることを示す。

## 0. どの文書を扱うかを決める

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| open-draft | manual:sho-doc-open | - | TEI の draft JSON を開く |
```

## 1. 文書のどこに何があるかを見る

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| read-regions | screen:sho-edit-regions | - | unmapped を先に確認する |
```

## 2. 表示を決める（原文は変えない）

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| choose-display | ui:sho-edit-display | - | 表示の変更は文書を書き換えない |
```

## 3. 直す場所を特定する

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| locate-cell | screen:sho-edit-regions | - | region key と sha を控える |
```

## 4. 直す

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| replace-text | manual:sho-edit-replace | - | 旧い文字列を新しい文字列へ置き換える |
```

## 5. 保存を確かめる

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| verify-save | manual:sho-doc-verify | - | 保存後に再読取りして確かめる |
```

## 6. TEI に戻す

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| return-to-tei | manual:sho-edit-tei | - | 生成されたブロックを TEI へ戻す |
```

## 7. 失敗したとき

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| recover-refusal | job:sho-recovery | - | 拒否の理由を読み、障害注入は試験専用に限る |
```
