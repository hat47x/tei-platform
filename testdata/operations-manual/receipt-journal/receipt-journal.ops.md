---
manual: receipt-journal-operations
title: 受領表（receipt journal）の運用手順
status: current
verified-by: saveunit-receipt-tests
verified-at: 2026-12-10
---

# 受領表（receipt journal）の運用手順

多階層保存の `receipt required` を満たすための受領表を、配備先の運用として
用意し、照会する手順。受領表は業務の宣言ではなく運用基盤なので、この手順書は
Application を宣言しない。手順の根拠は設計文書
plan/design/MULTI_LEVEL_SAVE_INPUT_DESIGN_2026-12.md の §10 である。

## 表を用意する

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| run-ddl | manual:receipt-table-ddl | ok | `ReceiptTableDDL` が返すDDLを配備先で実行する。Storeは裏でスキーマを作らない |
| name-table | manual:receipt-table-naming | ok | 表名は配備先の構成で `WithReceipts` へ渡す。環境ごとの対応は #8096 の未決事項 |
```

## 確定結果を照会する

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| lookup-before-resend | manual:receipt-lookup | - | 再送の前に `LookupReceipt` で確定結果を照会する。`found` が無いことと読み取り失敗を区別する |
| keep-one-row-per-operation | manual:receipt-identity | ok | 操作IDの主キーが再記録を拒む。再送は記録を作らず照会へ回る |
```

## 記録が欠けたとき

保存の Commit 後に記録だけが失敗した場合、返る語は `SAVE_RECEIPT_FAILED` であり、
意味は「行は保存済みで記録が欠けた」である。このとき再送せず、照会で確定を確かめる。

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| read-effect-unknown | manual:receipt-effect-unknown | - | `EffectUnknown` を「効果なし」と読み替えない |
| confirm-by-lookup | manual:receipt-confirm | ok | 照会で記録の有無を確かめてから次の判断をする |
```
