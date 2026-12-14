---
manual: receipt-journal-operations
title: 受領表（receipt journal）の運用手順
status: current
verified-by: collection-adapter-receipt-tests
verified-at: 2026-12-13
---

# 受領表（receipt journal）の運用手順

多階層保存の `receipt required` を満たすための受領表を、配備先の運用として
用意し、照会する手順。受領表は業務の宣言ではなく運用基盤なので、この手順書は
Application を宣言しない。手順の根拠は設計文書
plan/design/MULTI_LEVEL_SAVE_INPUT_DESIGN_2026-12.md の §10 である。

## 表を用意する

受領表は配備先が作る。製品はスキーマを作らず、表名は起動時設定から受け取る。

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| run-ddl | manual:receipt-table-ddl | ok | `receiptjournal.New(表名).DDL()` が返すDDLを配備先で実行する。製品は裏でスキーマを作らない |
| name-table | manual:receipt-table-naming | ok | 表名は起動時設定で渡す（CLI は `tei collection-save -receipts`、Studio は `-write-receipts`）。モデル・環境宣言・Host 構成からは導かない。未供給なら `receipt required` の能力は効果の前に拒否される |
```

## 確定結果を照会する

再送の前に、操作IDで確定結果を照会する。

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| lookup-before-resend | manual:receipt-lookup | - | 再送の前に `LookupReceipt` で確定結果を照会する。`found` が無いことと読み取り失敗を区別する |
| keep-one-row-per-operation | manual:receipt-identity | ok | 操作IDの主キーが再記録を拒む。再送は記録を作らず照会へ回る |
```

## 記録の位置と、記録が欠けたとき

採用経路（`standardadapter.CollectionAdapter`）は、集合の置き換えと受領の記録を
**同じ物理トランザクション**で行う。記録の書き込みが失敗すれば効果も commit されない
ので、この経路は「行は確定・記録だけ欠けた」窓を作らない。汎用保存機構
（`saveunit`）の経路には commit 後の記録が別にあり、その経路では
`SAVE_RECEIPT_FAILED` と `EffectUnknown` が返り得る。どちらの経路でも、記録を
「効果なし」と読み替えない。

**照会の `found` が偽でも「適用されなかった」ではない。** 記録が欠けている
（外部で削除された等）ときは、行が確定済みでも照会は「その操作の記録が無い」と
答える。この答えは `unknown`（まだ分からない）であり、`not-applied`
（適用されなかった）ではない。`found` 偽を「未適用」と読んで再送すると、
同じ操作をもう一度適用してしまう。適用済みと読めるのは記録が実在するときだけである。

```tei-ops-step
| step id | action | expect | note |
| --- | --- | --- | --- |
| read-effect-unknown | manual:receipt-effect-unknown | - | 技術的な失敗や `EffectUnknown` を「効果なし」と読み替えない。採用経路は同一トランザクションなので記録の欠落は起きないが、外部で記録が消えた場合は起き得る |
| confirm-by-lookup | manual:receipt-confirm | ok | 照会で記録の有無を確かめてから次の判断をする。同じ操作ID・同じ要求の再送は保存済みの結果を返し（`replayed`）、同じ操作ID・別の要求は宣言された `conflict` を返す |
| found-false-is-unknown | manual:receipt-found-false | - | `found` 偽は `unknown`。現在の開示資格・業務キーによる独立照会・安全な再送条件が成立するまで保留する |
```
